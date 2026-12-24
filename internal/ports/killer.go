package ports

import (
	"context"
	"fmt"
	"os/exec"
	"syscall"
	"time"

	"gatewatch/internal/model"
)

// KillOptions configures how a port owner should be terminated.
type KillOptions struct {
	Force         bool
	Tree          bool
	UseDocker     bool
	VerifyTimeout time.Duration
}

// KillEntry terminates the process or Docker container holding entry's port.
func KillEntry(ctx context.Context, entry model.PortEntry, opts KillOptions) model.KillResult {
	if opts.VerifyTimeout <= 0 {
		opts.VerifyTimeout = 2500 * time.Millisecond
	}

	// Container stop path
	if opts.UseDocker && entry.Container != nil && entry.Container.Name != "" {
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
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(cctx, runtime, action, entry.Container.Name)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return model.KillResult{
				Port:          entry.Port,
				ContainerName: entry.Container.Name,
				Signal:        sigLabel,
				Released:      false,
				Message:       fmt.Sprintf("falha ao executar %s %s: %v (%s)", sigLabel, entry.Container.Name, err, string(out)),
			}
		}
		released := waitUntilTCPFree(entry.Port, entry.Protocol, opts.VerifyTimeout)
		msg := fmt.Sprintf("container %s parado (%s)", entry.Container.Name, sigLabel)
		if !released {
			msg += " — porta ainda pode estar liberando"
		}
		return model.KillResult{
			Port:          entry.Port,
			ContainerName: entry.Container.Name,
			Signal:        sigLabel,
			Released:      released,
			Message:       msg,
		}
	}

	// Process signal path
	pid := entry.Process.PID
	if pid <= 0 {
		return model.KillResult{
			Port:     entry.Port,
			Signal:   "none",
			Released: false,
			Message:  fmt.Sprintf("PID indisponível para a porta %d (tente rodar com sudo ou use docker stop)", entry.Port),
		}
	}
	if pid == 1 {
		return model.KillResult{
			Port:     entry.Port,
			PID:      pid,
			Signal:   "blocked",
			Released: false,
			Message:  "recusado: PID 1 (init do sistema) não pode ser encerrado pelo gatewatch",
		}
	}

	sig := syscall.SIGTERM
	sigName := "SIGTERM"
	if opts.Force {
		sig = syscall.SIGKILL
		sigName = "SIGKILL"
	}

	targets := []int{pid}
	if opts.Tree {
		targets = collectTreePIDs(pid, 4)
	}

	var firstErr error
	killed := 0
	for i := len(targets) - 1; i >= 0; i-- {
		targetPID := targets[i]
		if targetPID <= 1 {
			continue
		}
		if err := syscall.Kill(targetPID, sig); err != nil {
			if err != syscall.ESRCH && firstErr == nil {
				firstErr = err
			}
			continue
		}
		killed++
	}

	if killed == 0 && firstErr != nil {
		return model.KillResult{
			Port:     entry.Port,
			PID:      pid,
			Signal:   sigName,
			Tree:     opts.Tree,
			Released: false,
			Message:  fmt.Sprintf("erro ao enviar %s para PID %d: %v", sigName, pid, firstErr),
		}
	}

	released := waitUntilTCPFree(entry.Port, entry.Protocol, opts.VerifyTimeout)
	var msg string
	if opts.Tree && len(targets) > 1 {
		msg = fmt.Sprintf("%s enviado para árvore do PID %d (%d processos)", sigName, pid, killed)
	} else {
		msg = fmt.Sprintf("%s enviado para %s (PID %d)", sigName, entry.DisplayName(), pid)
	}
	if released {
		msg += fmt.Sprintf(" — porta %d liberada", entry.Port)
	} else if !opts.Force {
		msg += fmt.Sprintf(" — porta %d ainda ocupada (tente SIGKILL / -9)", entry.Port)
	} else {
		msg += fmt.Sprintf(" — porta %d ainda responde", entry.Port)
	}

	return model.KillResult{
		Port:     entry.Port,
		PID:      pid,
		Signal:   sigName,
		Tree:     opts.Tree,
		Released: released,
		Message:  msg,
	}
}

func collectTreePIDs(rootPID int, maxDepth int) []int {
	seen := make(map[int]bool)
	var order []int
	var walk func(pid, depth int)
	walk = func(pid, depth int) {
		if pid <= 1 || seen[pid] || depth > maxDepth {
			return
		}
		seen[pid] = true
		order = append(order, pid)
		for _, child := range FindChildPIDs(pid) {
			walk(child, depth+1)
		}
	}
	walk(rootPID, 0)
	return order
}

func waitUntilTCPFree(port int, proto model.Protocol, timeout time.Duration) bool {
	if proto == model.ProtoUDP {
		time.Sleep(150 * time.Millisecond)
		return true
	}
	deadline := time.Now().Add(timeout)
	for {
		if IsPortFree(port) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// WaitForPort polls until the TCP port becomes free (untilFree=true) or open (untilFree=false).
func WaitForPort(ctx context.Context, port int, untilFree bool, interval time.Duration) error {
	if interval <= 0 {
		interval = 250 * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	check := func() bool {
		free := IsPortFree(port)
		if untilFree {
			return free
		}
		return !free
	}
	if check() {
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
			if check() {
				return nil
			}
		}
	}
}
