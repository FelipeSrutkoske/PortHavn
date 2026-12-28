package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/FelipeSrutkoske/PortHavn/internal/model"
	"github.com/FelipeSrutkoske/PortHavn/internal/ports"
)

func TestDiffSaveCompareShowDeleteNoKills(t *testing.T) {
	baseFile := filepath.Join(t.TempDir(), "baseline.json")
	sc := &stubScanner{
		entries: []model.PortEntry{
			{Port: 3000, Protocol: model.ProtoTCP, Address: "127.0.0.1", Service: "Web", Process: model.ProcessInfo{PID: 100, Name: "node"}},
			{Port: 5432, Protocol: model.ProtoTCP, Address: "127.0.0.1", Service: "PostgreSQL", Process: model.ProcessInfo{PID: 200, Name: "postgres"}},
		},
	}
	killCalls := 0
	deps := cliDeps{
		newScanner: func() ports.Scanner { return sc },
		killEntry: func(ctx context.Context, entry model.PortEntry, opts ports.KillOptions) model.KillResult {
			killCalls++
			return model.KillResult{}
		},
	}

	// diff before save errors clearly.
	cmd := newRootCmdWithDeps(deps)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"diff", "--file", baseFile})
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error when no baseline exists yet")
	}

	// save baseline.
	var stdout bytes.Buffer
	cmd = newRootCmdWithDeps(deps)
	cmd.SetOut(&stdout)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"diff", "save", "--project", "demo", "--file", baseFile})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("diff save failed: %v", err)
	}

	// show baseline.
	stdout.Reset()
	cmd = newRootCmdWithDeps(deps)
	cmd.SetOut(&stdout)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"diff", "show", "--file", baseFile})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("diff show failed: %v", err)
	}
	if !strings.Contains(stdout.String(), "demo") || !strings.Contains(stdout.String(), "3000/TCP") {
		t.Fatalf("unexpected diff show output:\n%s", stdout.String())
	}

	// Mutate scan: 3000 escalates local -> all interfaces, 5432 removed, 5173 added.
	sc.entries = []model.PortEntry{
		{Port: 3000, Protocol: model.ProtoTCP, Address: "0.0.0.0", Service: "Web", Process: model.ProcessInfo{PID: 101, Name: "node"}},
		{Port: 5173, Protocol: model.ProtoTCP, Address: "127.0.0.1", Service: "Vite", Process: model.ProcessInfo{PID: 300, Name: "vite"}},
	}

	stdout.Reset()
	cmd = newRootCmdWithDeps(deps)
	cmd.SetOut(&stdout)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"diff", "--file", baseFile})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("diff text failed: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "local -> todas as interfaces") || !strings.Contains(out, "5173/TCP") || !strings.Contains(out, "5432/TCP") {
		t.Fatalf("expected escalation, added, and removed highlights:\n%s", out)
	}

	stdout.Reset()
	cmd = newRootCmdWithDeps(deps)
	cmd.SetOut(&stdout)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"diff", "--file", baseFile, "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("diff json failed: %v", err)
	}
	var diff ports.BaselineDiff
	if err := json.Unmarshal(stdout.Bytes(), &diff); err != nil {
		t.Fatalf("invalid diff JSON: %v\n%s", err, stdout.String())
	}
	if !diff.HasChanges || !diff.HasEscalation || len(diff.Added) != 1 || len(diff.Removed) != 1 || len(diff.ExposureChanges) != 1 {
		t.Fatalf("unexpected diff JSON: %+v", diff)
	}

	// delete baseline.
	cmd = newRootCmdWithDeps(deps)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"diff", "delete", "--file", baseFile})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("diff delete failed: %v", err)
	}

	if killCalls != 0 {
		t.Fatalf("diff commands must never invoke kill, got %d calls", killCalls)
	}
}

func TestKillDryRunAndExactParityWithConfirmedKill(t *testing.T) {
	ssLine := `tcp   LISTEN 0      511                0.0.0.0:3000         0.0.0.0:*    users:(("node",pid=9001,fd=21),("node",pid=9002,fd=22))`
	parsed := ports.ParseSS(ssLine)
	parsed[0].Process.StartID = "1001"

	sc := &stubScanner{entries: parsed}
	var executed []struct {
		pid    int
		tree   bool
		docker bool
		force  bool
		sig    string
	}
	deps := cliDeps{
		newScanner: func() ports.Scanner { return sc },
		enrichProc: func(p *model.ProcessInfo) {
			if p.PID == 9002 {
				p.Name = "node-worker"
				p.StartID = "2002"
			}
		},
		inspectTree: func(pid int) ports.TreeResult {
			if pid == 9001 {
				return ports.TreeResult{PIDs: []int{9001, 9101, 9102}, Supported: true}
			}
			return ports.TreeResult{PIDs: []int{pid}, Supported: false, Warning: "/proc indisponível"}
		},
		killEntry: func(ctx context.Context, entry model.PortEntry, opts ports.KillOptions) model.KillResult {
			sig := "SIGTERM"
			if opts.UseDocker {
				sig = "docker stop"
				if opts.Force {
					sig = "docker kill"
				}
			} else if opts.Force {
				sig = "SIGKILL"
			}
			executed = append(executed, struct {
				pid    int
				tree   bool
				docker bool
				force  bool
				sig    string
			}{
				pid:    entry.Process.PID,
				tree:   opts.Tree,
				docker: opts.UseDocker,
				force:  opts.Force,
				sig:    sig,
			})
			return model.KillResult{Port: entry.Port, PID: entry.Process.PID, Signal: sig, Tree: opts.Tree, Released: true, State: "free", Message: "ok"}
		},
	}

	// 1. Invalid proto is still rejected before scanning in --dry-run.
	sc.calls = 0
	cmd := newRootCmdWithDeps(deps)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"kill", "3000", "--dry-run", "--proto", "tpc"})
	if err := cmd.Execute(); err == nil || sc.calls != 0 {
		t.Fatalf("expected invalid proto rejected before scan in dry-run, err=%v calls=%d", err, sc.calls)
	}

	// 2. --dry-run --all --tree --json emits full preview WITHOUT --yes and with ZERO kills.
	var stdout bytes.Buffer
	cmd = newRootCmdWithDeps(deps)
	cmd.SetOut(&stdout)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"kill", "3000", "--dry-run", "--all", "--tree", "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("dry-run failed: %v", err)
	}
	if len(executed) != 0 {
		t.Fatalf("dry-run must send zero signals, got %+v", executed)
	}
	var plan ports.KillPlan
	if err := json.Unmarshal(stdout.Bytes(), &plan); err != nil {
		t.Fatalf("invalid dry-run JSON: %v\n%s", err, stdout.String())
	}
	if !plan.DryRun || len(plan.Targets) != 2 || plan.Fingerprint == "" {
		t.Fatalf("unexpected dry-run plan: %+v", plan)
	}
	if !reflect.DeepEqual(plan.Targets[0].Descendants, []int{9101, 9102}) || plan.Targets[1].DisplayName != "node-worker" {
		t.Fatalf("unexpected target details in plan: %+v", plan.Targets)
	}
	if len(plan.Warnings) != 1 || !strings.Contains(plan.Warnings[0], "/proc") {
		t.Fatalf("expected tree warning surfaced in plan: %+v", plan.Warnings)
	}

	// 3. Text dry-run prints human preview with zero kills.
	stdout.Reset()
	cmd = newRootCmdWithDeps(deps)
	cmd.SetOut(&stdout)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"kill", "3000", "--dry-run", "--tree"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("text dry-run failed: %v", err)
	}
	if len(executed) != 0 {
		t.Fatalf("text dry-run must send zero signals, got %+v", executed)
	}
	text := stdout.String()
	if !strings.Contains(text, "9001") || !strings.Contains(text, "9002") || !strings.Contains(text, "9101, 9102") || !strings.Contains(text, plan.Fingerprint) {
		t.Fatalf("unexpected text dry-run output:\n%s", text)
	}

	// 4. Real confirmed kill against the exact same snapshot must match the dry-run set 1:1.
	stdout.Reset()
	cmd = newRootCmdWithDeps(deps)
	cmd.SetOut(&stdout)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"kill", "3000", "--all", "--tree", "--yes", "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("confirmed kill failed: %v", err)
	}
	if len(executed) != len(plan.Targets) {
		t.Fatalf("executed count %d != preview count %d", len(executed), len(plan.Targets))
	}
	for i, pt := range plan.Targets {
		got := executed[i]
		if got.pid != pt.PID || got.sig != pt.Action || got.tree != pt.Tree || got.docker != pt.UseDocker {
			t.Fatalf("target %d mismatch between dry-run %+v and executed %+v", i, pt, got)
		}
	}

	// 5. Dry-run on ambiguous container surfaces blocked action without erroring or signaling.
	executed = nil
	sc.entries = []model.PortEntry{
		{
			Port:               8080,
			Protocol:           model.ProtoTCP,
			Address:            "0.0.0.0",
			Process:            model.ProcessInfo{PID: 500, Name: "docker-proxy"},
			ContainerAmbiguous: true,
			ContainerCandidates: []*model.ContainerInfo{
				{ID: "id-a", Name: "web-a", Runtime: "docker"},
				{ID: "id-b", Name: "web-b", Runtime: "docker"},
			},
		},
	}
	stdout.Reset()
	cmd = newRootCmdWithDeps(deps)
	cmd.SetOut(&stdout)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"kill", "8080", "--dry-run", "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("dry-run on ambiguous container should preview cleanly, got %v", err)
	}
	var ambPlan ports.KillPlan
	if err := json.Unmarshal(stdout.Bytes(), &ambPlan); err != nil {
		t.Fatalf("invalid ambiguous dry-run JSON: %v", err)
	}
	if len(ambPlan.Targets) != 1 || ambPlan.Targets[0].Action != "blocked" || len(executed) != 0 {
		t.Fatalf("expected blocked preview with 0 kills, got plan=%+v executed=%+v", ambPlan, executed)
	}

	// 6. Dry-run on free port returns empty targets plan.
	sc.entries = nil
	stdout.Reset()
	cmd = newRootCmdWithDeps(deps)
	cmd.SetOut(&stdout)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"kill", "9999", "--dry-run", "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("dry-run on free port failed: %v", err)
	}
	var emptyPlan ports.KillPlan
	if err := json.Unmarshal(stdout.Bytes(), &emptyPlan); err != nil {
		t.Fatalf("invalid empty dry-run JSON: %v", err)
	}
	if !emptyPlan.DryRun || len(emptyPlan.Targets) != 0 {
		t.Fatalf("expected empty dry-run plan, got %+v", emptyPlan)
	}
}

func TestKillScanFailedCodeAndBlockedInteractivePrompt(t *testing.T) {
	// 1. Scanner failure in --json and --dry-run --json must emit code "scan_failed", not "invalid_pid_selection".
	failScanner := &stubScanner{err: errors.New("ss/lsof indisponível")}
	killCalls := 0
	deps := cliDeps{
		newScanner: func() ports.Scanner { return failScanner },
		killEntry: func(ctx context.Context, entry model.PortEntry, opts ports.KillOptions) model.KillResult {
			killCalls++
			return model.KillResult{}
		},
	}

	for _, args := range [][]string{
		{"kill", "3000", "--json", "--yes"},
		{"kill", "3000", "--dry-run", "--json"},
	} {
		var stdout bytes.Buffer
		cmd := newRootCmdWithDeps(deps)
		cmd.SetOut(&stdout)
		cmd.SetErr(&bytes.Buffer{})
		cmd.SetArgs(args)
		if err := cmd.Execute(); err == nil {
			t.Fatalf("expected error for %v", args)
		}
		var payload killErrorJSON
		if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
			t.Fatalf("invalid JSON for %v: %v\n%s", args, err, stdout.String())
		}
		if payload.Code != "scan_failed" || !strings.Contains(payload.Error, "ss/lsof indisponível") {
			t.Fatalf("unexpected error payload for %v: %+v", args, payload)
		}
	}

	// 2. Blocked single target (PID 1 and PID 0) in interactive mode must print reason and refuse without prompting "Enviar blocked?".
	for _, pid := range []int{0, 1} {
		sc := &stubScanner{entries: []model.PortEntry{
			{Port: 22, Protocol: model.ProtoTCP, Address: "0.0.0.0", Process: model.ProcessInfo{PID: pid, Name: "init", Unknown: pid == 0}},
		}}
		deps.newScanner = func() ports.Scanner { return sc }
		var stdout bytes.Buffer
		cmd := newRootCmdWithDeps(deps)
		cmd.SetOut(&stdout)
		cmd.SetErr(&bytes.Buffer{})
		cmd.SetIn(strings.NewReader("s\n"))
		cmd.SetArgs([]string{"kill", "22"})
		err := cmd.Execute()
		if err == nil {
			t.Fatalf("expected blocked error for PID %d", pid)
		}
		out := stdout.String()
		if strings.Contains(out, "Enviar blocked?") {
			t.Fatalf("must not prompt 'Enviar blocked?' for PID %d, got:\n%s", pid, out)
		}
		if !strings.Contains(out, "bloqueio:") {
			t.Fatalf("expected blocked reason printed for PID %d, got:\n%s", pid, out)
		}
	}

	if killCalls != 0 {
		t.Fatalf("expected 0 kill calls, got %d", killCalls)
	}
}
