package ports

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"

	"havn/internal/model"
)

// Scanner collects currently listening ports.
type Scanner interface {
	Scan(ctx context.Context) (model.Snapshot, error)
}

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
			key := string(e.Protocol) + ":" + strconv.Itoa(e.Port)
			if c, ok := dockerMap[key]; ok {
				e.Container = c
			}
		}
		Classify(e)
	}

	if hiddenCount > 0 && warning == "" {
		warning = fmt.Sprintf("%d porta(s) do sistema sem permissão de PID — use sudo havn para ver tudo", hiddenCount)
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
			if e.Container == nil {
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

// SortEntries sorts entries in place.
func SortEntries(entries []model.PortEntry, mode model.SortMode, desc bool) {
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		var less bool
		switch mode {
		case model.SortRelevance:
			ra, rb := a.CategoryRank(), b.CategoryRank()
			if ra != rb {
				less = ra < rb
			} else if a.Port != b.Port {
				less = a.Port < b.Port
			} else {
				less = a.Protocol < b.Protocol
			}
		case model.SortPID:
			less = a.Process.PID < b.Process.PID
		case model.SortProcess:
			na, nb := strings.ToLower(a.DisplayName()), strings.ToLower(b.DisplayName())
			if na != nb {
				less = na < nb
			} else {
				less = a.Port < b.Port
			}
		case model.SortMemory:
			if a.Process.MemoryKB != b.Process.MemoryKB {
				less = a.Process.MemoryKB < b.Process.MemoryKB
			} else {
				less = a.Port < b.Port
			}
		case model.SortUptime:
			// Newer start time = smaller uptime
			if a.Process.StartTime != b.Process.StartTime {
				less = a.Process.StartTime > b.Process.StartTime
			} else {
				less = a.Port < b.Port
			}
		default: // SortPort
			if a.Port != b.Port {
				less = a.Port < b.Port
			} else if a.Protocol != b.Protocol {
				less = a.Protocol < b.Protocol
			} else {
				less = a.Address < b.Address
			}
		}
		if desc {
			return !less
		}
		return less
	})
}

// FindByPort returns all entries listening on a given port.
func FindByPort(entries []model.PortEntry, port int, proto model.Protocol) []model.PortEntry {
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

// IsPortFree checks whether a TCP port can currently be bound on loopback and wildcard.
func IsPortFree(port int) bool {
	if port <= 0 || port > 65535 {
		return false
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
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
