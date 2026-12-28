package ports

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/FelipeSrutkoske/PortHavn/internal/model"
)

const defaultMaxTreeDepth = 32

var (
	killSignal = syscall.Kill
	dockerExec = func(ctx context.Context, runtime, action, ref string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, runtime, action, ref)
		return cmd.CombinedOutput()
	}
)

// KillOptions configures how a port owner should be terminated.
type KillOptions struct {
	Force         bool
	Tree          bool
	UseDocker     bool
	VerifyTimeout time.Duration
	Scanner       Scanner
}

// TreeResult summarizes detected descendant PIDs and platform or depth limits.
type TreeResult struct {
	PIDs      []int
	Truncated bool
	Supported bool
	Warning   string
}

// KillTargetPlan describes the exact action that would be executed for one resolved owner.
type KillTargetPlan struct {
	Port                int                    `json:"port"`
	Protocol            model.Protocol         `json:"protocol"`
	Address             string                 `json:"address"`
	DisplayName         string                 `json:"display_name"`
	PID                 int                    `json:"pid,omitempty"`
	StartID             string                 `json:"start_id,omitempty"`
	StartTime           int64                  `json:"start_time_unix,omitempty"`
	Container           *model.ContainerInfo   `json:"container,omitempty"`
	ContainerAmbiguous  bool                   `json:"container_ambiguous,omitempty"`
	ContainerCandidates []*model.ContainerInfo `json:"container_candidates,omitempty"`
	UseDocker           bool                   `json:"use_docker"`
	Action              string                 `json:"action"`
	Tree                bool                   `json:"tree,omitempty"`
	TreePIDs            []int                  `json:"tree_pids,omitempty"`
	Descendants         []int                  `json:"descendants,omitempty"`
	IsSystem            bool                   `json:"is_system,omitempty"`
	DangerReason        string                 `json:"danger_reason,omitempty"`
	BlockedReason       string                 `json:"blocked_reason,omitempty"`
	Warning             string                 `json:"warning,omitempty"`
	Entry               model.PortEntry        `json:"-"`
}

// KillPlan is a non-destructive preview of the exact resolved target set for a port.
type KillPlan struct {
	Port        int              `json:"port"`
	Protocol    model.Protocol   `json:"protocol,omitempty"`
	DryRun      bool             `json:"dry_run"`
	Fingerprint string           `json:"fingerprint"`
	Targets     []KillTargetPlan `json:"targets"`
	Warnings    []string         `json:"warnings,omitempty"`
}

// BuildTargetPlan resolves the exact signal/container action and detected tree for entry without side effects.
func BuildTargetPlan(entry model.PortEntry, opts KillOptions, inspectTree func(int) TreeResult) KillTargetPlan {
	useDocker := opts.UseDocker && entry.Container != nil && !entry.ContainerAmbiguous
	plan := KillTargetPlan{
		Port:                entry.Port,
		Protocol:            entry.Protocol,
		Address:             entry.Address,
		DisplayName:         entry.DisplayName(),
		PID:                 entry.Process.PID,
		StartID:             entry.Process.StartID,
		StartTime:           entry.Process.StartTime,
		Container:           entry.Container,
		ContainerAmbiguous:  entry.ContainerAmbiguous,
		ContainerCandidates: entry.ContainerCandidates,
		UseDocker:           useDocker,
		Tree:                opts.Tree && !useDocker,
		IsSystem:            entry.Process.IsSystem,
		DangerReason:        entry.Process.DangerWhy,
		Entry:               entry,
	}

	if entry.ContainerAmbiguous {
		plan.Action = "blocked"
		plan.BlockedReason = fmt.Sprintf("associação de container ambígua na porta %d (%s)", entry.Port, formatContainerCandidates(entry.ContainerCandidates))
		plan.Warning = plan.BlockedReason
		return plan
	}
	if useDocker {
		if entry.Container.ID == "" && entry.Container.Name == "" {
			plan.Action = "blocked"
			plan.BlockedReason = fmt.Sprintf("identificador de container ausente na porta %d", entry.Port)
			return plan
		}
		if opts.Force {
			plan.Action = "docker kill"
		} else {
			plan.Action = "docker stop"
		}
		return plan
	}
	if entry.Process.PID <= 0 {
		plan.Action = "blocked"
		plan.BlockedReason = fmt.Sprintf("PID indisponível para a porta %d (tente rodar com sudo ou use docker stop)", entry.Port)
		return plan
	}
	if entry.Process.PID == 1 {
		plan.Action = "blocked"
		plan.BlockedReason = "recusado: PID 1 (init do sistema) não pode ser encerrado pelo porthavn"
		return plan
	}
	if opts.Force {
		plan.Action = "SIGKILL"
	} else {
		plan.Action = "SIGTERM"
	}
	if plan.Tree {
		if inspectTree == nil {
			inspectTree = InspectTree
		}
		tree := inspectTree(entry.Process.PID)
		plan.TreePIDs = tree.PIDs
		if len(tree.PIDs) > 1 {
			plan.Descendants = append([]int(nil), tree.PIDs[1:]...)
		}
		plan.Warning = tree.Warning
	}
	return plan
}

// ComputeKillPlanFingerprint returns a stable hash over resolved target identities, actions, and tree PIDs.
func ComputeKillPlanFingerprint(targets []KillTargetPlan) string {
	h := sha256.New()
	for _, t := range targets {
		cid := ""
		if t.Container != nil {
			cid = containerIdentity(t.Container)
		}
		fmt.Fprintf(h, "%s:%d:%s|pid=%d|start=%s:%d|cid=%s|amb=%t|act=%s|tree=%v\n",
			t.Protocol, t.Port, normalizeHostAddr(t.Address),
			t.PID, t.StartID, t.StartTime, cid, t.ContainerAmbiguous, t.Action, t.TreePIDs)
	}
	return hex.EncodeToString(h.Sum(nil)[:8])
}

// InspectTree discovers the process tree rooted at rootPID using the default depth limit.
func InspectTree(rootPID int) TreeResult {
	return collectTreePIDs(rootPID, defaultMaxTreeDepth)
}

// RevalidateTarget verifies via scanner that the target socket owner, process start
// identity, and container ID still match immediately before acting.
func RevalidateTarget(ctx context.Context, scanner Scanner, target model.PortEntry, useDocker bool) error {
	snap, err := scanner.Scan(ctx)
	if err != nil {
		return fmt.Errorf("falha ao revalidar dono da porta %d: %w", target.Port, err)
	}

	targetAddr := normalizeHostAddr(target.Address)
	var matching []model.PortEntry
	for _, e := range snap.Entries {
		if e.Protocol != target.Protocol || e.Port != target.Port {
			continue
		}
		if normalizeHostAddr(e.Address) != targetAddr {
			continue
		}
		matching = append(matching, e)
	}
	if len(matching) == 0 {
		return fmt.Errorf("alvo não está mais ocupando a porta %d/%s em %s; atualize e tente novamente",
			target.Port, strings.ToUpper(string(target.Protocol)), target.Address)
	}

	if useDocker || target.Container != nil {
		if target.ContainerAmbiguous || target.Container == nil {
			return fmt.Errorf("associação de container na porta %d é ambígua; ação automática bloqueada", target.Port)
		}
		wantID := containerIdentity(target.Container)
		matchedContainer := false
		for _, e := range matching {
			if e.ContainerAmbiguous {
				return fmt.Errorf("associação de container na porta %d tornou-se ambígua; selecione novamente", target.Port)
			}
			if e.Container != nil && containerIdentity(e.Container) == wantID {
				matchedContainer = true
				break
			}
		}
		if !matchedContainer {
			return fmt.Errorf("container da porta %d mudou desde a seleção; atualize e selecione novamente", target.Port)
		}
		if useDocker {
			return nil
		}
	}

	if target.Process.PID <= 0 {
		return nil
	}

	for _, e := range matching {
		if !containsPID(e.AllPIDs(), target.Process.PID) {
			continue
		}
		if target.Container == nil && (e.Container != nil || e.ContainerAmbiguous) {
			return fmt.Errorf("porta %d passou a estar associada a um container; selecione novamente", target.Port)
		}
		if e.Process.PID == target.Process.PID {
			if target.Process.StartID != "" && e.Process.StartID != target.Process.StartID {
				return fmt.Errorf("processo PID %d mudou desde a seleção (reuso de PID detectado); selecione novamente", target.Process.PID)
			}
			if target.Process.StartID == "" && target.Process.StartTime > 0 && e.Process.StartTime != target.Process.StartTime {
				return fmt.Errorf("processo PID %d mudou desde a seleção (início alterado); selecione novamente", target.Process.PID)
			}
			return nil
		}
		// Secondary owner (ExtraPIDs): Scan only enriches the primary PID, so verify identity via /proc directly.
		if target.Process.StartID != "" {
			curStartID, statErr := readProcStartID(target.Process.PID)
			if statErr != nil || curStartID != target.Process.StartID {
				return fmt.Errorf("processo PID %d mudou desde a seleção (reuso de PID detectado); selecione novamente", target.Process.PID)
			}
		} else if target.Process.StartTime > 0 {
			info, statErr := os.Stat(filepath.Join(procRoot, strconv.Itoa(target.Process.PID)))
			if statErr != nil || info.ModTime().Unix() != target.Process.StartTime {
				return fmt.Errorf("processo PID %d mudou desde a seleção (início alterado); selecione novamente", target.Process.PID)
			}
		}
		return nil
	}
	return fmt.Errorf("dono da porta %d mudou desde a seleção (PID %d não ocupa mais o socket); selecione novamente",
		target.Port, target.Process.PID)
}

func containsPID(pids []int, target int) bool {
	for _, p := range pids {
		if p == target {
			return true
		}
	}
	return false
}

// KillEntry terminates the process or Docker container holding entry's port.
func KillEntry(ctx context.Context, entry model.PortEntry, opts KillOptions) model.KillResult {
	if opts.VerifyTimeout <= 0 {
		opts.VerifyTimeout = 2500 * time.Millisecond
	}

	containerName := ""
	if entry.Container != nil {
		containerName = entry.Container.Name
	}

	if opts.UseDocker && entry.ContainerAmbiguous {
		names := formatContainerCandidates(entry.ContainerCandidates)
		msg := fmt.Sprintf("recusado: associação de container ambígua na porta %d (%s)", entry.Port, names)
		return model.KillResult{
			Port:     entry.Port,
			Signal:   "blocked",
			Released: false,
			State:    "blocked",
			Error:    msg,
			Message:  msg,
		}
	}

	if opts.Scanner != nil {
		if err := RevalidateTarget(ctx, opts.Scanner, entry, opts.UseDocker); err != nil {
			msg := err.Error()
			return model.KillResult{
				Port:          entry.Port,
				PID:           entry.Process.PID,
				ContainerName: containerName,
				Signal:        "aborted",
				Released:      false,
				State:         "changed",
				Changed:       true,
				Error:         msg,
				Message:       msg,
			}
		}
	}

	// Container stop path
	if opts.UseDocker && entry.Container != nil && (entry.Container.ID != "" || entry.Container.Name != "") {
		action := "stop"
		sigLabel := "docker stop"
		if opts.Force {
			action = "kill"
			sigLabel = "docker kill"
		}
		runtime := entry.Container.Runtime
		if runtime == "" {
			runtime = "docker"
		}
		containerRef := entry.Container.ID
		if containerRef == "" {
			containerRef = entry.Container.Name
		}
		display := entry.Container.Name
		if display == "" {
			display = containerRef
		}
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		out, err := dockerExec(cctx, runtime, action, containerRef)
		if err != nil {
			msg := fmt.Sprintf("falha ao executar %s %s: %v (%s)", sigLabel, display, err, string(out))
			return model.KillResult{
				Port:          entry.Port,
				ContainerName: display,
				Signal:        sigLabel,
				Released:      false,
				State:         string(PortListening),
				Error:         err.Error(),
				Message:       msg,
			}
		}
		status, verifyErr := waitUntilPortFree(ctx, entry.Port, entry.Address, entry.Protocol, opts)
		released := status == PortFree
		msg := fmt.Sprintf("container %s parado (%s)", display, sigLabel)
		errText := ""
		switch status {
		case PortFree:
			msg += fmt.Sprintf(" — porta %d liberada", entry.Port)
		case PortIndeterminate:
			errText = errString(verifyErr)
			msg += fmt.Sprintf(" — não foi possível confirmar liberação da porta %d (estado indeterminado: %s)", entry.Port, errText)
		default:
			msg += fmt.Sprintf(" — porta %d ainda ocupada", entry.Port)
		}
		return model.KillResult{
			Port:          entry.Port,
			ContainerName: display,
			Signal:        sigLabel,
			Released:      released,
			State:         string(status),
			Error:         errText,
			Message:       msg,
		}
	}

	// Process signal path
	pid := entry.Process.PID
	if pid <= 0 {
		msg := fmt.Sprintf("PID indisponível para a porta %d (tente rodar com sudo ou use docker stop)", entry.Port)
		return model.KillResult{
			Port:     entry.Port,
			Signal:   "none",
			Released: false,
			State:    "blocked",
			Error:    msg,
			Message:  msg,
		}
	}
	if pid == 1 {
		msg := "recusado: PID 1 (init do sistema) não pode ser encerrado pelo porthavn"
		return model.KillResult{
			Port:     entry.Port,
			PID:      pid,
			Signal:   "blocked",
			Released: false,
			State:    "blocked",
			Error:    msg,
			Message:  msg,
		}
	}

	sig := syscall.SIGTERM
	sigName := "SIGTERM"
	if opts.Force {
		sig = syscall.SIGKILL
		sigName = "SIGKILL"
	}

	targets := []int{pid}
	treeWarning := ""
	if opts.Tree {
		tree := collectTreePIDs(pid, defaultMaxTreeDepth)
		targets = tree.PIDs
		treeWarning = tree.Warning
	}

	var firstErr error
	killed := 0
	for i := len(targets) - 1; i >= 0; i-- {
		targetPID := targets[i]
		if targetPID <= 1 {
			continue
		}
		if err := killSignal(targetPID, sig); err != nil {
			if err != syscall.ESRCH && firstErr == nil {
				firstErr = err
			}
			continue
		}
		killed++
	}

	if killed == 0 && firstErr != nil {
		msg := fmt.Sprintf("erro ao enviar %s para PID %d: %v", sigName, pid, firstErr)
		return model.KillResult{
			Port:     entry.Port,
			PID:      pid,
			Signal:   sigName,
			Tree:     opts.Tree,
			TreePIDs: targets,
			Released: false,
			State:    string(PortListening),
			Error:    firstErr.Error(),
			Warning:  treeWarning,
			Message:  msg,
		}
	}

	status, verifyErr := waitUntilPortFree(ctx, entry.Port, entry.Address, entry.Protocol, opts)
	released := status == PortFree
	var msg string
	if opts.Tree && len(targets) > 1 {
		msg = fmt.Sprintf("%s enviado para árvore do PID %d (%d processos)", sigName, pid, killed)
	} else {
		msg = fmt.Sprintf("%s enviado para %s (PID %d)", sigName, entry.DisplayName(), pid)
	}
	errText := ""
	switch status {
	case PortFree:
		msg += fmt.Sprintf(" — porta %d liberada", entry.Port)
	case PortIndeterminate:
		errText = errString(verifyErr)
		msg += fmt.Sprintf(" — não foi possível confirmar liberação da porta %d (estado indeterminado: %s)", entry.Port, errText)
	default:
		if !opts.Force {
			msg += fmt.Sprintf(" — porta %d ainda ocupada (tente SIGKILL / -9)", entry.Port)
		} else {
			msg += fmt.Sprintf(" — porta %d ainda responde", entry.Port)
		}
	}
	if treeWarning != "" {
		msg += " | aviso: " + treeWarning
	}

	var treePIDs []int
	if opts.Tree {
		treePIDs = targets
	}
	return model.KillResult{
		Port:     entry.Port,
		PID:      pid,
		Signal:   sigName,
		Tree:     opts.Tree,
		TreePIDs: treePIDs,
		Released: released,
		State:    string(status),
		Error:    errText,
		Warning:  treeWarning,
		Message:  msg,
	}
}

func formatContainerCandidates(candidates []*model.ContainerInfo) string {
	parts := make([]string, 0, len(candidates))
	for _, c := range candidates {
		if c == nil {
			continue
		}
		if c.ID != "" {
			parts = append(parts, fmt.Sprintf("%s (%s)", c.Name, c.ID))
		} else {
			parts = append(parts, c.Name)
		}
	}
	return strings.Join(parts, ", ")
}

func errString(err error) string {
	if err == nil {
		return "erro desconhecido"
	}
	return err.Error()
}

func collectTreePIDs(rootPID int, maxDepth int) TreeResult {
	if rootPID <= 1 {
		return TreeResult{PIDs: []int{rootPID}, Supported: HasProc()}
	}
	if !HasProc() {
		return TreeResult{
			PIDs:      []int{rootPID},
			Supported: false,
			Warning:   "/proc indisponível nesta plataforma: apenas o processo principal será encerrado (descendentes não puderam ser enumerados)",
		}
	}

	seen := make(map[int]bool)
	var order []int
	truncated := false
	var walk func(pid, depth int)
	walk = func(pid, depth int) {
		if pid <= 1 || seen[pid] {
			return
		}
		seen[pid] = true
		order = append(order, pid)
		children, _, _ := FindChildPIDsDetailed(pid)
		if depth >= maxDepth {
			if len(children) > 0 {
				truncated = true
			}
			return
		}
		for _, child := range children {
			walk(child, depth+1)
		}
	}
	walk(rootPID, 0)

	warning := ""
	if truncated {
		warning = fmt.Sprintf("árvore de processos excedeu a profundidade máxima (%d): alguns descendentes podem ter sido omitidos", maxDepth)
	}
	return TreeResult{
		PIDs:      order,
		Truncated: truncated,
		Supported: true,
		Warning:   warning,
	}
}

func waitUntilPortFree(ctx context.Context, port int, addr string, proto model.Protocol, opts KillOptions) (PortProbeStatus, error) {
	checkOnce := func() (PortProbeStatus, error) {
		if proto == model.ProtoUDP {
			scanner := opts.Scanner
			if scanner == nil {
				scanner = NewSystemScanner()
			}
			snap, err := scanner.Scan(ctx)
			if err != nil {
				return PortIndeterminate, err
			}
			for _, e := range snap.Entries {
				if e.Protocol == model.ProtoUDP && e.Port == port && addressesOverlap(e.Address, addr) {
					return PortListening, nil
				}
			}
			return PortFree, nil
		}

		// For injected mock scanners (non-SystemScanner), verify against the scanner directly.
		if opts.Scanner != nil {
			if _, isSystem := opts.Scanner.(*SystemScanner); !isSystem {
				snap, err := opts.Scanner.Scan(ctx)
				if err != nil {
					return PortIndeterminate, err
				}
				for _, e := range snap.Entries {
					if e.Protocol == model.ProtoTCP && e.Port == port && addressesOverlap(e.Address, addr) {
						return PortListening, nil
					}
				}
				return PortFree, nil
			}
		}

		// System TCP verification checks the requested address (including IPv6) and distinguishes errors.
		res := ProbeTCPPort(port, addr)
		if res.Status != PortFree {
			return res.Status, res.Err
		}
		if opts.Scanner != nil {
			snap, err := opts.Scanner.Scan(ctx)
			if err != nil {
				return PortIndeterminate, err
			}
			for _, e := range snap.Entries {
				if e.Protocol == model.ProtoTCP && e.Port == port && addressesOverlap(e.Address, addr) {
					return PortListening, nil
				}
			}
		}
		return PortFree, nil
	}

	deadline := time.Now().Add(opts.VerifyTimeout)
	for {
		status, err := checkOnce()
		if status == PortFree {
			return PortFree, nil
		}
		if status == PortIndeterminate {
			return PortIndeterminate, err
		}
		if time.Now().After(deadline) {
			return PortListening, nil
		}
		timer := time.NewTimer(100 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return PortIndeterminate, ctx.Err()
		case <-timer.C:
		}
	}
}

// WaitForPort polls until the TCP port becomes free (untilFree=true) or open (untilFree=false)
// across IPv4 and IPv6.
func WaitForPort(ctx context.Context, port int, untilFree bool, interval time.Duration) error {
	return WaitForPortAddr(ctx, port, "", untilFree, interval)
}

// WaitForPortAddr polls until the TCP port on addr becomes free (untilFree=true) or
// listening (untilFree=false), surfacing indeterminate probe errors instead of assuming occupancy.
func WaitForPortAddr(ctx context.Context, port int, addr string, untilFree bool, interval time.Duration) error {
	if interval <= 0 {
		interval = 250 * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	check := func() (bool, error) {
		res := ProbeTCPPort(port, addr)
		if res.Status == PortIndeterminate {
			return false, fmt.Errorf("estado indeterminado ao verificar porta %d (%s): %w", port, res.Address, res.Err)
		}
		if untilFree {
			return res.Status == PortFree, nil
		}
		return res.Status == PortListening, nil
	}

	if done, err := check(); err != nil {
		return err
	} else if done {
		return nil
	}
	for {
		select {
		case <-ctx.Done():
			state := "livre"
			if !untilFree {
				state = "em escuta"
			}
			return fmt.Errorf("timeout esperando porta %d ficar %s", port, state)
		case <-ticker.C:
			if done, err := check(); err != nil {
				return err
			} else if done {
				return nil
			}
		}
	}
}
