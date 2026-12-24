package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"havn/internal/model"
	"havn/internal/ports"
)

type stubScanner struct {
	entries []model.PortEntry
	err     error
	calls   int
}

func (s *stubScanner) Scan(ctx context.Context) (model.Snapshot, error) {
	s.calls++
	if s.err != nil {
		return model.Snapshot{}, s.err
	}
	cp := make([]model.PortEntry, len(s.entries))
	copy(cp, s.entries)
	return model.Snapshot{Entries: cp, Source: "stub"}, nil
}

func TestKillJSONRequiresYes(t *testing.T) {
	sc := &stubScanner{
		entries: []model.PortEntry{
			{
				Port:     3000,
				Protocol: model.ProtoTCP,
				Address:  "127.0.0.1",
				Process:  model.ProcessInfo{PID: 1234, Name: "node"},
			},
		},
	}
	killCalls := 0
	deps := cliDeps{
		newScanner: func() ports.Scanner { return sc },
		killEntry: func(ctx context.Context, entry model.PortEntry, opts ports.KillOptions) model.KillResult {
			killCalls++
			return model.KillResult{Port: entry.Port, PID: entry.Process.PID, Signal: "SIGTERM", Released: true, State: "free", Message: "ok"}
		},
	}

	var stdout, stderr bytes.Buffer
	cmd := newRootCmdWithDeps(deps)
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"kill", "3000", "--json"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error when --json is passed without --yes")
	}
	if killCalls != 0 {
		t.Fatalf("expected 0 kill calls without --yes, got %d", killCalls)
	}
	var payload killErrorJSON
	if jErr := json.Unmarshal(stdout.Bytes(), &payload); jErr != nil {
		t.Fatalf("expected valid structured JSON error, got %q (err=%v)", stdout.String(), jErr)
	}
	if payload.Code != "confirmation_required" || payload.Error == "" {
		t.Fatalf("unexpected error payload: %+v", payload)
	}

	// Explicit --yes must proceed and emit JSON KillResult array.
	stdout.Reset()
	stderr.Reset()
	cmd = newRootCmdWithDeps(deps)
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"kill", "3000", "--json", "--yes"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("expected --json --yes to succeed, got %v", err)
	}
	if killCalls != 1 {
		t.Fatalf("expected 1 kill call with --yes, got %d", killCalls)
	}
	var results []model.KillResult
	if jErr := json.Unmarshal(stdout.Bytes(), &results); jErr != nil {
		t.Fatalf("expected valid JSON results, got %q (err=%v)", stdout.String(), jErr)
	}
	if len(results) != 1 || !results[0].Released {
		t.Fatalf("unexpected kill results: %+v", results)
	}
}

func TestInvalidProtoRejectedBeforeScan(t *testing.T) {
	sc := &stubScanner{
		entries: []model.PortEntry{
			{Port: 5353, Protocol: model.ProtoTCP, Address: "127.0.0.1", Process: model.ProcessInfo{PID: 100, Name: "tcp-svc"}},
			{Port: 5353, Protocol: model.ProtoUDP, Address: "127.0.0.1", Process: model.ProcessInfo{PID: 200, Name: "udp-svc"}},
		},
	}
	var killed []int
	deps := cliDeps{
		newScanner: func() ports.Scanner { return sc },
		killEntry: func(ctx context.Context, entry model.PortEntry, opts ports.KillOptions) model.KillResult {
			killed = append(killed, entry.Process.PID)
			return model.KillResult{Port: entry.Port, PID: entry.Process.PID, Released: true, State: "free", Message: "ok"}
		},
	}

	for _, args := range [][]string{
		{"kill", "5353", "--proto", "tpc", "--yes"},
		{"kill", "5353", "--proto", "", "--yes"},
		{"who", "5353", "--proto", "tpc"},
		{"inspect", "5353", "--proto", "icmp"},
	} {
		sc.calls = 0
		killed = nil
		var stdout, stderr bytes.Buffer
		cmd := newRootCmdWithDeps(deps)
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		cmd.SetArgs(args)
		if err := cmd.Execute(); err == nil {
			t.Fatalf("expected error for args %v", args)
		}
		if sc.calls != 0 {
			t.Fatalf("expected 0 scanner calls for invalid proto %v, got %d", args, sc.calls)
		}
		if len(killed) != 0 {
			t.Fatalf("expected 0 kill calls for invalid proto %v, got %v", args, killed)
		}
	}

	// Valid protocols select only the matching entry.
	for _, tc := range []struct {
		proto   string
		wantPID int
	}{
		{"tcp", 100},
		{"UDP", 200},
	} {
		killed = nil
		var stdout bytes.Buffer
		cmd := newRootCmdWithDeps(deps)
		cmd.SetOut(&stdout)
		cmd.SetErr(&bytes.Buffer{})
		cmd.SetArgs([]string{"kill", "5353", "--proto", tc.proto, "--yes", "--json"})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("kill --proto %s failed: %v", tc.proto, err)
		}
		if len(killed) != 1 || killed[0] != tc.wantPID {
			t.Fatalf("proto %s: expected killed=[%d], got %v", tc.proto, tc.wantPID, killed)
		}
	}
}

func TestKillJSONPreservesFailureExitCode(t *testing.T) {
	sc := &stubScanner{
		entries: []model.PortEntry{
			{Port: 3000, Protocol: model.ProtoTCP, Address: "127.0.0.1", Process: model.ProcessInfo{PID: 101, Name: "a"}},
			{Port: 3000, Protocol: model.ProtoUDP, Address: "127.0.0.1", Process: model.ProcessInfo{PID: 102, Name: "b"}},
		},
	}
	deps := cliDeps{
		newScanner: func() ports.Scanner { return sc },
		killEntry: func(ctx context.Context, entry model.PortEntry, opts ports.KillOptions) model.KillResult {
			if entry.Process.PID == 101 {
				return model.KillResult{Port: 3000, PID: 101, Signal: "SIGTERM", Released: true, State: "free", Message: "ok"}
			}
			return model.KillResult{Port: 3000, PID: 102, Signal: "SIGTERM", Released: false, State: "occupied", Error: "operation not permitted", Message: "falha"}
		},
	}

	var stdout bytes.Buffer
	cmd := newRootCmdWithDeps(deps)
	cmd.SetOut(&stdout)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"kill", "3000", "--all", "--yes", "--json"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected non-nil error (non-zero exit) when one target fails in JSON mode")
	}
	var results []model.KillResult
	if jErr := json.Unmarshal(stdout.Bytes(), &results); jErr != nil {
		t.Fatalf("expected valid JSON output even on partial failure, got %q (err=%v)", stdout.String(), jErr)
	}
	if len(results) != 2 || !results[0].Released || results[1].Released {
		t.Fatalf("unexpected partial failure JSON results: %+v", results)
	}
}

func TestKillJSONPartialFailureDifferentSockets(t *testing.T) {
	cases := []struct {
		name    string
		entries []model.PortEntry
	}{
		{
			name: "different_protocols",
			entries: []model.PortEntry{
				{Port: 3000, Protocol: model.ProtoTCP, Address: "127.0.0.1", Process: model.ProcessInfo{PID: 101, Name: "tcp-svc"}},
				{Port: 3000, Protocol: model.ProtoUDP, Address: "127.0.0.1", Process: model.ProcessInfo{PID: 102, Name: "udp-svc"}},
			},
		},
		{
			name: "different_addresses",
			entries: []model.PortEntry{
				{Port: 3000, Protocol: model.ProtoTCP, Address: "127.0.0.1", Process: model.ProcessInfo{PID: 101, Name: "svc-a"}},
				{Port: 3000, Protocol: model.ProtoTCP, Address: "127.0.0.2", Process: model.ProcessInfo{PID: 102, Name: "svc-b"}},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sc := &stubScanner{entries: tc.entries}
			deps := cliDeps{
				newScanner: func() ports.Scanner { return sc },
				killEntry: func(ctx context.Context, entry model.PortEntry, opts ports.KillOptions) model.KillResult {
					if entry.Process.PID == 101 {
						return model.KillResult{Port: 3000, PID: 101, Signal: "SIGTERM", Released: false, State: "listening", Message: "ainda ocupada"}
					}
					return model.KillResult{Port: 3000, PID: 102, Signal: "SIGTERM", Released: true, State: "free", Message: "liberada"}
				},
			}
			var stdout bytes.Buffer
			cmd := newRootCmdWithDeps(deps)
			cmd.SetOut(&stdout)
			cmd.SetErr(&bytes.Buffer{})
			cmd.SetArgs([]string{"kill", "3000", "--all", "--yes", "--json"})
			if err := cmd.Execute(); err == nil {
				t.Fatalf("expected non-nil error when first distinct socket remained listening")
			}
			var results []model.KillResult
			if jErr := json.Unmarshal(stdout.Bytes(), &results); jErr != nil {
				t.Fatalf("expected valid JSON output, got %q (err=%v)", stdout.String(), jErr)
			}
			if len(results) != 2 || results[0].Released || !results[1].Released {
				t.Fatalf("unexpected results: %+v", results)
			}
		})
	}
}

func TestKillBlocksAmbiguousContainer(t *testing.T) {
	sc := &stubScanner{
		entries: []model.PortEntry{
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
	var stdout bytes.Buffer
	cmd := newRootCmdWithDeps(deps)
	cmd.SetOut(&stdout)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"kill", "8080", "--yes", "--json"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error refusing ambiguous container target")
	}
	if killCalls != 0 {
		t.Fatalf("expected 0 kill calls for ambiguous container, got %d", killCalls)
	}
	var payload killErrorJSON
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("expected valid JSON error, got %q: %v", stdout.String(), err)
	}
	if payload.Code != "ambiguous_container" {
		t.Fatalf("unexpected code: %+v", payload)
	}
}

func TestKillMultipleSocketOwnersFromSSLine(t *testing.T) {
	ssLine := `tcp   LISTEN 0      511                0.0.0.0:3000         0.0.0.0:*    users:(("node",pid=9001,fd=21),("node",pid=9002,fd=22))`
	parsed := ports.ParseSS(ssLine)
	if len(parsed) != 1 || parsed[0].Process.PID != 9001 || len(parsed[0].ExtraPIDs) != 1 || parsed[0].ExtraPIDs[0] != 9002 {
		t.Fatalf("unexpected parsed ss entry: %+v", parsed)
	}

	makeDeps := func(alive map[int]bool, killed *[]int) cliDeps {
		sc := &stubScanner{}
		buildEntries := func() []model.PortEntry {
			var pids []int
			for _, p := range []int{9001, 9002} {
				if alive[p] {
					pids = append(pids, p)
				}
			}
			if len(pids) == 0 {
				return nil
			}
			e := parsed[0]
			e.Process.PID = pids[0]
			e.ExtraPIDs = nil
			if len(pids) > 1 {
				e.ExtraPIDs = pids[1:]
			}
			return []model.PortEntry{e}
		}
		sc.entries = buildEntries()
		return cliDeps{
			newScanner: func() ports.Scanner {
				sc.entries = buildEntries()
				return sc
			},
			enrichProc: func(p *model.ProcessInfo) {},
			killEntry: func(ctx context.Context, entry model.PortEntry, opts ports.KillOptions) model.KillResult {
				*killed = append(*killed, entry.Process.PID)
				delete(alive, entry.Process.PID)
				sc.entries = buildEntries()
				stillOccupied := len(sc.entries) > 0
				state := "free"
				if stillOccupied {
					state = "occupied"
				}
				return model.KillResult{
					Port:     entry.Port,
					PID:      entry.Process.PID,
					Signal:   "SIGTERM",
					Released: !stillOccupied,
					State:    state,
					Message:  "killed",
				}
			},
		}
	}

	// 1. --yes without --pid or --all must refuse ambiguity and list both owners.
	var killed []int
	var stdout bytes.Buffer
	cmd := newRootCmdWithDeps(makeDeps(map[int]bool{9001: true, 9002: true}, &killed))
	cmd.SetOut(&stdout)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"kill", "3000", "--yes", "--json"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error with multiple owners and --yes without --pid/--all")
	}
	if len(killed) != 0 {
		t.Fatalf("expected 0 kills, got %v", killed)
	}
	if !strings.Contains(stdout.String(), "9001") || !strings.Contains(stdout.String(), "9002") {
		t.Fatalf("expected both owners in output, got:\n%s", stdout.String())
	}

	// 2. Interactive selection of only owner 1 kills 9001 and reports port still occupied.
	killed = nil
	stdout.Reset()
	cmd = newRootCmdWithDeps(makeDeps(map[int]bool{9001: true, 9002: true}, &killed))
	cmd.SetOut(&stdout)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetIn(strings.NewReader("1\n"))
	cmd.SetArgs([]string{"kill", "3000"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error because PID 9002 still holds port 3000")
	}
	if !strings.Contains(stdout.String(), "[1]") || !strings.Contains(stdout.String(), "[2]") ||
		!strings.Contains(stdout.String(), "9001") || !strings.Contains(stdout.String(), "9002") {
		t.Fatalf("expected numbered owner list, got:\n%s", stdout.String())
	}
	if len(killed) != 1 || killed[0] != 9001 {
		t.Fatalf("expected only PID 9001 killed, got %v", killed)
	}

	// 3. --all --yes --json kills both owners, re-checking occupancy after each, ending free.
	killed = nil
	stdout.Reset()
	cmd = newRootCmdWithDeps(makeDeps(map[int]bool{9001: true, 9002: true}, &killed))
	cmd.SetOut(&stdout)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"kill", "3000", "--all", "--yes", "--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("expected --all to free port 3000, got %v", err)
	}
	if len(killed) != 2 || killed[0] != 9001 || killed[1] != 9002 {
		t.Fatalf("expected [9001 9002] killed, got %v", killed)
	}
	var results []model.KillResult
	if err := json.Unmarshal(stdout.Bytes(), &results); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(results) != 2 || results[0].Released || !results[1].Released {
		t.Fatalf("expected first step occupied and final step free, got %+v", results)
	}
}

func TestKillTreeShowsDescendantsAndWarningBeforeConfirm(t *testing.T) {
	sc := &stubScanner{
		entries: []model.PortEntry{
			{Port: 4000, Protocol: model.ProtoTCP, Address: "127.0.0.1", Process: model.ProcessInfo{PID: 500, Name: "app"}},
		},
	}
	killCalls := 0
	deps := cliDeps{
		newScanner: func() ports.Scanner { return sc },
		inspectTree: func(pid int) ports.TreeResult {
			return ports.TreeResult{
				PIDs:      []int{500, 501, 502},
				Supported: true,
				Warning:   "limite de profundidade atingido",
			}
		},
		killEntry: func(ctx context.Context, entry model.PortEntry, opts ports.KillOptions) model.KillResult {
			killCalls++
			return model.KillResult{}
		},
	}

	var stdout bytes.Buffer
	cmd := newRootCmdWithDeps(deps)
	cmd.SetOut(&stdout)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetIn(strings.NewReader("n\n"))
	cmd.SetArgs([]string{"kill", "4000", "--tree"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("unexpected cancel error: %v", err)
	}
	if killCalls != 0 {
		t.Fatalf("expected 0 kill calls on cancel, got %d", killCalls)
	}
	out := stdout.String()
	if !strings.Contains(out, "501, 502") || !strings.Contains(out, "limite de profundidade atingido") {
		t.Fatalf("expected descendants and warning before prompt, got:\n%s", out)
	}
}

func TestReadmeInstallCommandPassesEnv(t *testing.T) {
	readmeBytes, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatalf("failed to read README.md: %v", err)
	}
	var installLine string
	for _, line := range strings.Split(string(readmeBytes), "\n") {
		if strings.Contains(line, "INSTALL_DIR=") && strings.Contains(line, "VERSION=") && strings.Contains(line, "install.sh") {
			installLine = strings.TrimSpace(line)
			break
		}
	}
	if installLine == "" {
		t.Fatal("could not find env-configured install.sh example in README.md")
	}

	stubDir := t.TempDir()
	curlStub := filepath.Join(stubDir, "curl")
	stubScript := "#!/bin/sh\nprintf '%s\\n' 'printf \"INSTALL_DIR=%s VERSION=%s\\n\" \"${INSTALL_DIR:-default}\" \"${VERSION:-default}\"'\n"
	if err := os.WriteFile(curlStub, []byte(stubScript), 0o755); err != nil {
		t.Fatalf("failed to write curl stub: %v", err)
	}

	cmd := exec.Command("sh", "-c", installLine)
	cmd.Env = append(os.Environ(), "PATH="+stubDir+":"+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("failed running README install example %q: %v (%s)", installLine, err, string(out))
	}
	got := strings.TrimSpace(string(out))
	want := "INSTALL_DIR=/usr/local/bin VERSION=v0.1.0"
	if got != want {
		t.Fatalf("README install command %q produced %q, want %q", installLine, got, want)
	}
}
