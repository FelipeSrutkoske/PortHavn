package ports

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/FelipeSrutkoske/PortHavn/internal/model"
)

// Scanner collects currently listening ports.
type Scanner interface {
	Scan(ctx context.Context) (model.Snapshot, error)
}

// PortProbeStatus distinguishes free, actively listening, and unverifiable port states.
type PortProbeStatus string

const (
	PortFree          PortProbeStatus = "free"
	PortListening     PortProbeStatus = "listening"
	PortIndeterminate PortProbeStatus = "indeterminate"
)

// PortProbeResult summarizes the result of checking a port/address binding.
type PortProbeResult struct {
	Status  PortProbeStatus
	Address string
	Err     error
}

var tcpListen = net.Listen

// SystemScanner scans local Linux sockets via `ss` (falling back to `lsof`),
// enriches process metadata from `/proc`, and attaches Docker container info when available.
type SystemScanner struct {
	IncludeDocker bool
}

// NewSystemScanner creates the default local scanner.
func NewSystemScanner() *SystemScanner {
	return &SystemScanner{IncludeDocker: true}
}

// Scan gathers a fresh Snapshot of listening ports.
func (s *SystemScanner) Scan(ctx context.Context) (model.Snapshot, error) {
	var entries []model.PortEntry
	source := ""
	warning := ""

	if ssPath, err := exec.LookPath("ss"); err == nil {
		out, runErr := runCommand(ctx, ssPath, "-H", "-tulpn")
		if runErr == nil {
			entries = ParseSS(out)
			source = "ss"
		} else {
			warning = fmt.Sprintf("ss falhou (%v); tentando lsof", runErr)
		}
	}

	if source == "" {
		if lsofPath, err := exec.LookPath("lsof"); err == nil {
			out, runErr := runCommand(ctx, lsofPath, "-nP", "-iTCP", "-sTCP:LISTEN", "-iUDP")
			if runErr == nil || len(out) > 0 {
				entries = ParseLsof(out)
				source = "lsof"
				warning = ""
			} else {
				return model.Snapshot{}, fmt.Errorf("não foi possível listar portas com ss nem lsof: %w", runErr)
			}
		} else {
			return model.Snapshot{}, fmt.Errorf("nenhuma ferramenta encontrada (instale iproute2/ss ou lsof)")
		}
	}

	var dockerMap ContainerPortMap
	if s.IncludeDocker {
		dockerMap = FetchDockerPorts(ctx)
	}

	// Enrich each entry.
	hiddenCount := 0
	for i := range entries {
		e := &entries[i]
		if e.Process.PID > 0 {
			EnrichFromProc(&e.Process)
		} else {
			hiddenCount++
		}
		if dockerMap != nil {
			if c, ambiguous, candidates := dockerMap.Resolve(e.Protocol, e.Address, e.Port); ambiguous {
				e.ContainerAmbiguous = true
				e.ContainerCandidates = candidates
			} else if c != nil {
				e.Container = c
			}
		}
		Classify(e)
	}

	if hiddenCount > 0 && warning == "" {
		warning = fmt.Sprintf("%d porta(s) do sistema sem permissão de PID — use sudo porthavn para ver tudo", hiddenCount)
	}

	SortEntries(entries, model.SortRelevance, false)

	return model.Snapshot{
		Entries:   entries,
		Source:    source,
		Timestamp: time.Now(),
		Warning:   warning,
	}, nil
}

func runCommand(ctx context.Context, name string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, name, args...)
	out, err := cmd.Output()
	return string(out), err
}

// ApplyPinned marks entries matching pinned ports.
func ApplyPinned(entries []model.PortEntry, pinned map[int]bool) {
	for i := range entries {
		entries[i].Pinned = pinned[entries[i].Port]
	}
}

// FilterEntries returns entries matching category and search query.
func FilterEntries(entries []model.PortEntry, cat model.Category, query string) []model.PortEntry {
	out := make([]model.PortEntry, 0, len(entries))
	for _, e := range entries {
		switch cat {
		case model.CatAll:
		case model.CatDev:
			if e.Category != model.CatDev {
				continue
			}
		case model.CatDocker:
			if e.Container == nil && !e.ContainerAmbiguous {
				continue
			}
		case model.CatInfra:
			if e.Category != model.CatInfra {
				continue
			}
		case model.CatSystem:
			if e.Category != model.CatSystem {
				continue
			}
		case model.CatPinned:
			if !e.Pinned {
				continue
			}
		case model.CatTCP:
			if e.Protocol != model.ProtoTCP {
				continue
			}
		case model.CatUDP:
			if e.Protocol != model.ProtoUDP {
				continue
			}
		}
		if !e.MatchesQuery(query) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// SortEntries sorts entries in place with a strict weak ordering and deterministic tie-breakers.
func SortEntries(entries []model.PortEntry, mode model.SortMode, desc bool) {
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if mode == model.SortUptime {
			aZero := a.Process.StartTime <= 0
			bZero := b.Process.StartTime <= 0
			if aZero != bZero {
				// Unknown uptime always sorts last regardless of direction.
				return !aZero
			}
		}
		cmp := compareEntries(a, b, mode)
		if cmp != 0 {
			if desc {
				return cmp > 0
			}
			return cmp < 0
		}
		return compareTieBreak(a, b) < 0
	})
}

func compareEntries(a, b model.PortEntry, mode model.SortMode) int {
	switch mode {
	case model.SortRelevance:
		return cmpInt(a.CategoryRank(), b.CategoryRank())
	case model.SortPID:
		return cmpInt(a.Process.PID, b.Process.PID)
	case model.SortProcess:
		return strings.Compare(strings.ToLower(a.DisplayName()), strings.ToLower(b.DisplayName()))
	case model.SortMemory:
		return cmpInt64(a.Process.MemoryKB, b.Process.MemoryKB)
	case model.SortUptime:
		// Newer start time (larger Unix timestamp) means smaller uptime.
		return cmpInt64(b.Process.StartTime, a.Process.StartTime)
	default: // SortPort
		return cmpInt(a.Port, b.Port)
	}
}

func compareTieBreak(a, b model.PortEntry) int {
	if c := cmpInt(a.Port, b.Port); c != 0 {
		return c
	}
	if c := strings.Compare(string(a.Protocol), string(b.Protocol)); c != 0 {
		return c
	}
	if c := strings.Compare(a.Address, b.Address); c != 0 {
		return c
	}
	return cmpInt(a.Process.PID, b.Process.PID)
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func cmpInt64(a, b int64) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// FindByPort returns all entries listening on a given port.
// An invalid non-empty proto matches nothing rather than widening the selection.
func FindByPort(entries []model.PortEntry, port int, proto model.Protocol) []model.PortEntry {
	if proto != "" && proto != model.ProtoTCP && proto != model.ProtoUDP {
		return nil
	}
	var out []model.PortEntry
	for _, e := range entries {
		if e.Port != port {
			continue
		}
		if proto != "" && e.Protocol != proto {
			continue
		}
		out = append(out, e)
	}
	return out
}

// ProbeTCPPort checks whether a TCP port on addr (or across IPv4+IPv6 when addr is empty/"*")
// is free, actively listening (EADDRINUSE), or indeterminate due to an error such as EACCES/EPERM.
func ProbeTCPPort(port int, addr string) PortProbeResult {
	if port <= 0 || port > 65535 {
		return PortProbeResult{
			Status:  PortIndeterminate,
			Address: addr,
			Err:     fmt.Errorf("porta inválida: %d", port),
		}
	}

	probeOne := func(network, host string, required bool) PortProbeResult {
		target := net.JoinHostPort(host, strconv.Itoa(port))
		ln, err := tcpListen(network, target)
		if err == nil {
			_ = ln.Close()
			return PortProbeResult{Status: PortFree, Address: host}
		}
		if errors.Is(err, syscall.EADDRINUSE) {
			return PortProbeResult{Status: PortListening, Address: host, Err: err}
		}
		if !required && (errors.Is(err, syscall.EAFNOSUPPORT) || errors.Is(err, syscall.EADDRNOTAVAIL)) {
			return PortProbeResult{Status: PortFree, Address: host}
		}
		return PortProbeResult{Status: PortIndeterminate, Address: host, Err: err}
	}

	norm := normalizeHostAddr(addr)
	switch norm {
	case "*":
		res4 := probeOne("tcp4", "0.0.0.0", true)
		if res4.Status == PortListening {
			return res4
		}
		res6 := probeOne("tcp6", "::", false)
		if res6.Status == PortListening {
			return res6
		}
		if res4.Status == PortIndeterminate {
			return res4
		}
		if res6.Status == PortIndeterminate {
			return res6
		}
		return PortProbeResult{Status: PortFree, Address: "*"}
	case "0.0.0.0":
		return probeOne("tcp4", "0.0.0.0", true)
	case "::":
		return probeOne("tcp6", "::", true)
	default:
		if parsed, err := netip.ParseAddr(norm); err == nil {
			if parsed.Is6() {
				return probeOne("tcp6", norm, true)
			}
			return probeOne("tcp4", norm, true)
		}
		return probeOne("tcp", norm, true)
	}
}

// IsPortFree reports whether a TCP port is confirmed free across IPv4 and IPv6.
func IsPortFree(port int) bool {
	return ProbeTCPPort(port, "").Status == PortFree
}

// FindFreePorts finds up to count free TCP ports starting from start up to end.
func FindFreePorts(start, end, count int, occupied map[int]bool) []int {
	if start < 1 {
		start = 3000
	}
	if end < start || end > 65535 {
		end = 65535
	}
	if count < 1 {
		count = 1
	}
	var free []int
	for p := start; p <= end && len(free) < count; p++ {
		if occupied != nil && occupied[p] {
			continue
		}
		if IsPortFree(p) {
			free = append(free, p)
		}
	}
	return free
}
