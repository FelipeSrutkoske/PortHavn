package ports

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/FelipeSrutkoske/PortHavn/internal/model"
)

type mockScanner struct {
	fn func(ctx context.Context) (model.Snapshot, error)
}

func (m mockScanner) Scan(ctx context.Context) (model.Snapshot, error) {
	return m.fn(ctx)
}

func TestKillUDPStaysOccupiedAndIndeterminate(t *testing.T) {
	origKill := killSignal
	t.Cleanup(func() { killSignal = origKill })
	killSignal = func(pid int, sig syscall.Signal) error { return nil }

	entry := model.PortEntry{
		Port:     5353,
		Protocol: model.ProtoUDP,
		Address:  "127.0.0.1",
		Process:  model.ProcessInfo{PID: 4242, Name: "mdns"},
	}

	// Stays occupied for the entire timeout.
	occupiedScanner := mockScanner{fn: func(ctx context.Context) (model.Snapshot, error) {
		return model.Snapshot{Entries: []model.PortEntry{entry}}, nil
	}}
	res := KillEntry(context.Background(), entry, KillOptions{
		Scanner:       occupiedScanner,
		VerifyTimeout: 220 * time.Millisecond,
	})
	if res.Released || res.State != string(PortListening) {
		t.Fatalf("expected UDP occupied result, got %+v", res)
	}

	// Platform cannot verify after signaling -> indeterminate (not released).
	calls := 0
	indetScanner := mockScanner{fn: func(ctx context.Context) (model.Snapshot, error) {
		calls++
		if calls == 1 {
			return model.Snapshot{Entries: []model.PortEntry{entry}}, nil
		}
		return model.Snapshot{}, errors.New("ss/lsof indisponível")
	}}
	res = KillEntry(context.Background(), entry, KillOptions{
		Scanner:       indetScanner,
		VerifyTimeout: 200 * time.Millisecond,
	})
	if res.Released || res.State != string(PortIndeterminate) {
		t.Fatalf("expected UDP indeterminate result, got %+v", res)
	}

	// Disappears on post-kill scan -> released.
	calls = 0
	freeScanner := mockScanner{fn: func(ctx context.Context) (model.Snapshot, error) {
		calls++
		if calls == 1 {
			return model.Snapshot{Entries: []model.PortEntry{entry}}, nil
		}
		return model.Snapshot{}, nil
	}}
	res = KillEntry(context.Background(), entry, KillOptions{
		Scanner:       freeScanner,
		VerifyTimeout: 200 * time.Millisecond,
	})
	if !res.Released || res.State != string(PortFree) {
		t.Fatalf("expected UDP free result, got %+v", res)
	}
}

func TestKillEntryRevalidatesOwnerStartIDAndContainerID(t *testing.T) {
	origKill := killSignal
	origDocker := dockerExec
	t.Cleanup(func() {
		killSignal = origKill
		dockerExec = origDocker
	})

	signals := 0
	killSignal = func(pid int, sig syscall.Signal) error {
		signals++
		return nil
	}
	var dockerRefs []string
	dockerExec = func(ctx context.Context, runtime, action, ref string) ([]byte, error) {
		dockerRefs = append(dockerRefs, ref)
		return nil, nil
	}

	// 1. Different PID on socket -> abort.
	target := model.PortEntry{
		Port:     3000,
		Protocol: model.ProtoTCP,
		Address:  "127.0.0.1",
		Process:  model.ProcessInfo{PID: 1001, Name: "old", StartID: "111"},
	}
	swappedPID := mockScanner{fn: func(ctx context.Context) (model.Snapshot, error) {
		return model.Snapshot{Entries: []model.PortEntry{
			{Port: 3000, Protocol: model.ProtoTCP, Address: "127.0.0.1", Process: model.ProcessInfo{PID: 2002, Name: "new", StartID: "222"}},
		}}, nil
	}}
	res := KillEntry(context.Background(), target, KillOptions{Scanner: swappedPID, VerifyTimeout: 50 * time.Millisecond})
	if !res.Changed || res.Released || signals != 0 {
		t.Fatalf("expected abort when socket owner PID changed, got %+v signals=%d", res, signals)
	}

	// 2. Same PID reused with different StartID -> abort.
	reusedPID := mockScanner{fn: func(ctx context.Context) (model.Snapshot, error) {
		return model.Snapshot{Entries: []model.PortEntry{
			{Port: 3000, Protocol: model.ProtoTCP, Address: "127.0.0.1", Process: model.ProcessInfo{PID: 1001, Name: "reused", StartID: "999"}},
		}}, nil
	}}
	res = KillEntry(context.Background(), target, KillOptions{Scanner: reusedPID, VerifyTimeout: 50 * time.Millisecond})
	if !res.Changed || res.Released || signals != 0 {
		t.Fatalf("expected abort when PID StartID changed, got %+v signals=%d", res, signals)
	}

	// 3. Same container name but different container ID -> abort.
	dkTarget := model.PortEntry{
		Port:      5432,
		Protocol:  model.ProtoTCP,
		Address:   "0.0.0.0",
		Container: &model.ContainerInfo{ID: "old-id", Name: "app-db", Runtime: "docker"},
	}
	swappedContainer := mockScanner{fn: func(ctx context.Context) (model.Snapshot, error) {
		return model.Snapshot{Entries: []model.PortEntry{
			{Port: 5432, Protocol: model.ProtoTCP, Address: "0.0.0.0", Container: &model.ContainerInfo{ID: "new-id", Name: "app-db", Runtime: "docker"}},
		}}, nil
	}}
	res = KillEntry(context.Background(), dkTarget, KillOptions{UseDocker: true, Scanner: swappedContainer, VerifyTimeout: 50 * time.Millisecond})
	if !res.Changed || res.Released || len(dockerRefs) != 0 {
		t.Fatalf("expected abort when container ID changed, got %+v dockerRefs=%v", res, dockerRefs)
	}

	// 4. Matching container must invoke docker with Container.ID, not Name.
	calls := 0
	matchingContainer := mockScanner{fn: func(ctx context.Context) (model.Snapshot, error) {
		calls++
		if calls == 1 {
			return model.Snapshot{Entries: []model.PortEntry{dkTarget}}, nil
		}
		return model.Snapshot{}, nil
	}}
	res = KillEntry(context.Background(), dkTarget, KillOptions{UseDocker: true, Scanner: matchingContainer, VerifyTimeout: 50 * time.Millisecond})
	if !res.Released || len(dockerRefs) != 1 || dockerRefs[0] != "old-id" {
		t.Fatalf("expected docker stop with container ID 'old-id', got %+v dockerRefs=%v", res, dockerRefs)
	}

	// 5. Ambiguous container must be blocked.
	ambTarget := model.PortEntry{
		Port:               8080,
		Protocol:           model.ProtoTCP,
		Address:            "0.0.0.0",
		ContainerAmbiguous: true,
		ContainerCandidates: []*model.ContainerInfo{
			{ID: "a", Name: "web-a", Runtime: "docker"},
			{ID: "b", Name: "web-b", Runtime: "docker"},
		},
	}
	res = KillEntry(context.Background(), ambTarget, KillOptions{UseDocker: true})
	if res.State != "blocked" || res.Released || len(dockerRefs) != 1 {
		t.Fatalf("expected blocked ambiguous container, got %+v", res)
	}
}

func TestFindChildPIDsAndTree(t *testing.T) {
	origProc := procRoot
	origKill := killSignal
	t.Cleanup(func() {
		procRoot = origProc
		killSignal = origKill
	})

	// 1. Missing /proc reports unsupported with warning and selects only root.
	procRoot = filepath.Join(t.TempDir(), "missing-proc")
	tree := InspectTree(500)
	if tree.Supported || tree.Warning == "" || !reflect.DeepEqual(tree.PIDs, []int{500}) {
		t.Fatalf("expected unsupported warning with only root PID, got %+v", tree)
	}
	var killedPIDs []int
	killSignal = func(pid int, sig syscall.Signal) error {
		killedPIDs = append(killedPIDs, pid)
		return nil
	}
	calls := 0
	res := KillEntry(context.Background(), model.PortEntry{
		Port:     5000,
		Protocol: model.ProtoTCP,
		Address:  "127.0.0.1",
		Process:  model.ProcessInfo{PID: 500, Name: "app"},
	}, KillOptions{
		Tree: true,
		Scanner: mockScanner{fn: func(ctx context.Context) (model.Snapshot, error) {
			calls++
			if calls == 1 {
				return model.Snapshot{Entries: []model.PortEntry{
					{Port: 5000, Protocol: model.ProtoTCP, Address: "127.0.0.1", Process: model.ProcessInfo{PID: 500, Name: "app"}},
				}}, nil
			}
			return model.Snapshot{}, nil
		}},
		VerifyTimeout: 50 * time.Millisecond,
	})
	if res.Warning == "" || !reflect.DeepEqual(killedPIDs, []int{500}) {
		t.Fatalf("expected warning and single root kill without /proc, got res=%+v killed=%v", res, killedPIDs)
	}

	// 2. Non-main thread child and 5 levels of descendants.
	fakeProc := t.TempDir()
	procRoot = fakeProc
	writeTaskChildren := func(pid, tid int, children []int) {
		dir := filepath.Join(fakeProc, strconv.Itoa(pid), "task", strconv.Itoa(tid))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		parts := make([]string, len(children))
		for i, c := range children {
			parts[i] = strconv.Itoa(c)
		}
		if err := os.WriteFile(filepath.Join(dir, "children"), []byte(strings.Join(parts, " ")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Main thread 100 has no children; worker thread 199 spawned 101.
	writeTaskChildren(100, 100, nil)
	writeTaskChildren(100, 199, []int{101})
	writeTaskChildren(101, 101, []int{102})
	writeTaskChildren(102, 102, []int{103})
	writeTaskChildren(103, 103, []int{104})
	writeTaskChildren(104, 104, []int{105})
	writeTaskChildren(105, 105, nil)

	tree = InspectTree(100)
	want := []int{100, 101, 102, 103, 104, 105}
	if !tree.Supported || tree.Truncated || !reflect.DeepEqual(tree.PIDs, want) {
		t.Fatalf("expected full 5-level tree %v including worker thread child, got %+v", want, tree)
	}

	// Explicit lower depth cap reports truncation warning.
	trunc := collectTreePIDs(100, 3)
	if !trunc.Truncated || trunc.Warning == "" {
		t.Fatalf("expected truncation warning for depth limit 3, got %+v", trunc)
	}

	// 3. Fallback to /proc/*/status PPid when task/*/children is missing.
	fallbackProc := t.TempDir()
	procRoot = fallbackProc
	if err := os.MkdirAll(filepath.Join(fallbackProc, "200", "task", "200"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(fallbackProc, "201"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fallbackProc, "201", "status"), []byte("Name:\tworker\nPPid:\t200\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	children := FindChildPIDs(200)
	if !reflect.DeepEqual(children, []int{201}) {
		t.Fatalf("expected fallback PPid child [201], got %v", children)
	}
}

func TestReadProcStartIDHandlesParensInComm(t *testing.T) {
	origProc := procRoot
	t.Cleanup(func() { procRoot = origProc })

	fakeProc := t.TempDir()
	procRoot = fakeProc
	dir := filepath.Join(fakeProc, "777")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Field 1 pid, field 2 (comm with spaces and parens), fields 3..21, field 22 starttime = 987654.
	fieldsAfterParen := []string{"S", "1", "777", "777", "0", "-1", "0", "0", "0", "0", "0", "0", "0", "0", "0", "20", "0", "1", "0", "987654", "0"}
	stat := "777 (my (weird) proc) " + strings.Join(fieldsAfterParen, " ") + "\n"
	if err := os.WriteFile(filepath.Join(dir, "stat"), []byte(stat), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := readProcStartID(777)
	if err != nil || got != "987654" {
		t.Fatalf("expected starttime 987654, got %q err=%v", got, err)
	}
}

func TestRevalidateTargetExtraPIDReuseAndDockerDisabled(t *testing.T) {
	origProc := procRoot
	origKill := killSignal
	t.Cleanup(func() {
		procRoot = origProc
		killSignal = origKill
	})

	fakeProc := t.TempDir()
	procRoot = fakeProc
	writeStat := func(pid int, startID string) {
		dir := filepath.Join(fakeProc, strconv.Itoa(pid))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		fields := []string{"S", "1", strconv.Itoa(pid), strconv.Itoa(pid), "0", "-1", "0", "0", "0", "0", "0", "0", "0", "0", "0", "20", "0", "1", "0", startID, "0"}
		stat := strconv.Itoa(pid) + " (node) " + strings.Join(fields, " ") + "\n"
		if err := os.WriteFile(filepath.Join(dir, "stat"), []byte(stat), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var killed []int
	killSignal = func(pid int, sig syscall.Signal) error {
		killed = append(killed, pid)
		return nil
	}

	// Parse the two-owner ss line (9001 primary, 9002 extra).
	ssLine := `tcp   LISTEN 0      511                0.0.0.0:3000         0.0.0.0:*    users:(("node",pid=9001,fd=21),("node",pid=9002,fd=22))`
	parsed := ParseSS(ssLine)
	if len(parsed) != 1 || parsed[0].Process.PID != 9001 || len(parsed[0].ExtraPIDs) != 1 || parsed[0].ExtraPIDs[0] != 9002 {
		t.Fatalf("unexpected parsed ss line: %+v", parsed)
	}
	parsed[0].Process.StartID = "1001"

	// (a) Secondary owner PID 9002 reused with different starttime while 9001 stays primary -> abort.
	writeStat(9002, "9999")
	sc := mockScanner{fn: func(ctx context.Context) (model.Snapshot, error) {
		return model.Snapshot{Entries: parsed}, nil
	}}
	extraTarget := parsed[0]
	extraTarget.ExtraPIDs = nil
	extraTarget.Process = model.ProcessInfo{PID: 9002, Name: "node", StartID: "2002"}
	res := KillEntry(context.Background(), extraTarget, KillOptions{Scanner: sc, VerifyTimeout: 50 * time.Millisecond})
	if !res.Changed || res.Released || len(killed) != 0 {
		t.Fatalf("expected abort when secondary ExtraPID was reused, got %+v killed=%v", res, killed)
	}

	// Matching ExtraPID starttime exercises real KillEntry against the 2-owner ss line.
	writeStat(9002, "2002")
	calls := 0
	scFree := mockScanner{fn: func(ctx context.Context) (model.Snapshot, error) {
		calls++
		if calls == 1 {
			return model.Snapshot{Entries: parsed}, nil
		}
		// 9001 still holds the socket after killing 9002 -> occupied.
		still := parsed[0]
		still.ExtraPIDs = nil
		return model.Snapshot{Entries: []model.PortEntry{still}}, nil
	}}
	res = KillEntry(context.Background(), extraTarget, KillOptions{Scanner: scFree, VerifyTimeout: 50 * time.Millisecond})
	if res.Changed || res.Released || res.State != string(PortListening) || len(killed) != 1 || killed[0] != 9002 {
		t.Fatalf("expected KillEntry to signal 9002 and report socket still occupied by 9001, got %+v killed=%v", res, killed)
	}

	// (b) UseDocker=false with Container != nil must still revalidate PID and StartID.
	killed = nil
	dkProcTarget := model.PortEntry{
		Port:      5432,
		Protocol:  model.ProtoTCP,
		Address:   "0.0.0.0",
		Process:   model.ProcessInfo{PID: 3001, Name: "docker-proxy", StartID: "555"},
		Container: &model.ContainerInfo{ID: "same-id", Name: "app-db", Runtime: "docker"},
	}
	scSameContainerNewPID := mockScanner{fn: func(ctx context.Context) (model.Snapshot, error) {
		return model.Snapshot{Entries: []model.PortEntry{
			{
				Port:      5432,
				Protocol:  model.ProtoTCP,
				Address:   "0.0.0.0",
				Process:   model.ProcessInfo{PID: 3001, Name: "docker-proxy", StartID: "777"},
				Container: &model.ContainerInfo{ID: "same-id", Name: "app-db", Runtime: "docker"},
			},
		}}, nil
	}}
	res = KillEntry(context.Background(), dkProcTarget, KillOptions{
		UseDocker:     false,
		Scanner:       scSameContainerNewPID,
		VerifyTimeout: 50 * time.Millisecond,
	})
	if !res.Changed || res.Released || len(killed) != 0 {
		t.Fatalf("expected abort when UseDocker=false and StartID changed despite matching container ID, got %+v killed=%v", res, killed)
	}
}
