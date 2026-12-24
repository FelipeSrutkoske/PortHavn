package ports

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"havn/internal/model"
)

var procRoot = "/proc"

// HasProc reports whether the configured /proc filesystem is available on this platform.
func HasProc() bool {
	info, err := os.Stat(procRoot)
	return err == nil && info.IsDir()
}

// EnrichFromProc enriches ProcessInfo using Linux /proc/<pid> files.
func EnrichFromProc(p *model.ProcessInfo) {
	if p == nil || p.PID <= 0 {
		return
	}
	base := filepath.Join(procRoot, strconv.Itoa(p.PID))
	if _, err := os.Stat(base); err != nil {
		return
	}

	if cmdBytes, err := os.ReadFile(filepath.Join(base, "cmdline")); err == nil && len(cmdBytes) > 0 {
		p.Cmdline = formatCmdline(cmdBytes)
	}
	if p.Name == "" {
		if commBytes, err := os.ReadFile(filepath.Join(base, "comm")); err == nil {
			p.Name = strings.TrimSpace(string(commBytes))
		}
	}
	if cwd, err := os.Readlink(filepath.Join(base, "cwd")); err == nil {
		p.CWD = cwd
	}
	if exe, err := os.Readlink(filepath.Join(base, "exe")); err == nil {
		p.Exe = exe
	}

	if statusBytes, err := os.ReadFile(filepath.Join(base, "status")); err == nil {
		for _, line := range strings.Split(string(statusBytes), "\n") {
			switch {
			case strings.HasPrefix(line, "PPid:"):
				fields := strings.Fields(line)
				if len(fields) >= 2 {
					if ppid, err := strconv.Atoi(fields[1]); err == nil {
						p.PPID = ppid
					}
				}
			case strings.HasPrefix(line, "VmRSS:"):
				fields := strings.Fields(line)
				if len(fields) >= 2 {
					if kb, err := strconv.ParseInt(fields[1], 10, 64); err == nil {
						p.MemoryKB = kb
					}
				}
			case strings.HasPrefix(line, "Uid:"):
				fields := strings.Fields(line)
				if len(fields) >= 2 && p.User == "" {
					if u, err := user.LookupId(fields[1]); err == nil {
						p.User = u.Username
					} else {
						p.User = fields[1]
					}
				}
			}
		}
	}

	if p.PPID > 0 {
		if parentComm, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(p.PPID), "comm")); err == nil {
			p.ParentName = strings.TrimSpace(string(parentComm))
		}
	}

	if startID, err := readProcStartID(p.PID); err == nil {
		p.StartID = startID
	}

	// Process start time & uptime using /proc/<pid> directory mtime as reliable fallback.
	if info, err := os.Stat(base); err == nil {
		started := info.ModTime()
		p.StartTime = started.Unix()
		p.Uptime = formatDuration(time.Since(started))
	}

	p.Children = FindChildPIDs(p.PID)
	p.Unknown = false
}

// readProcStartID extracts field 22 (starttime in clock ticks) from /proc/<pid>/stat.
func readProcStartID(pid int) (string, error) {
	data, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "stat"))
	if err != nil {
		return "", err
	}
	raw := string(data)
	closeParen := strings.LastIndexByte(raw, ')')
	if closeParen == -1 || closeParen+1 >= len(raw) {
		return "", fmt.Errorf("formato inesperado em stat para PID %d", pid)
	}
	fields := strings.Fields(raw[closeParen+1:])
	// Field 3 (state) is index 0 after ')'; field 22 (starttime) is index 19.
	if len(fields) <= 19 {
		return "", fmt.Errorf("campos insuficientes em stat para PID %d", pid)
	}
	return fields[19], nil
}

// FindChildPIDs returns direct child PIDs of parentPID from /proc.
func FindChildPIDs(parentPID int) []int {
	children, _, _ := FindChildPIDsDetailed(parentPID)
	return children
}

// FindChildPIDsDetailed enumerates direct child PIDs across all threads of parentPID,
// falling back to scanning /proc/*/status when task children files are unavailable.
func FindChildPIDsDetailed(parentPID int) (children []int, warning string, supported bool) {
	if !HasProc() {
		return nil, "/proc indisponível nesta plataforma: não é possível enumerar processos filhos", false
	}
	if parentPID <= 0 {
		return nil, "", true
	}

	seen := make(map[int]bool)
	taskDir := filepath.Join(procRoot, strconv.Itoa(parentPID), "task")
	taskEntries, taskErr := os.ReadDir(taskDir)
	needFallback := taskErr != nil
	readAnyTask := false

	if taskErr == nil {
		for _, te := range taskEntries {
			if !te.IsDir() {
				continue
			}
			childrenPath := filepath.Join(taskDir, te.Name(), "children")
			data, err := os.ReadFile(childrenPath)
			if err != nil {
				needFallback = true
				continue
			}
			readAnyTask = true
			for _, f := range strings.Fields(string(data)) {
				if pid, convErr := strconv.Atoi(f); convErr == nil && pid > 0 && pid != parentPID {
					seen[pid] = true
				}
			}
		}
		if !readAnyTask {
			needFallback = true
		}
	}

	if needFallback {
		entries, err := os.ReadDir(procRoot)
		if err == nil {
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				pid, convErr := strconv.Atoi(e.Name())
				if convErr != nil || pid <= 0 || pid == parentPID {
					continue
				}
				statusBytes, readErr := os.ReadFile(filepath.Join(procRoot, e.Name(), "status"))
				if readErr != nil {
					continue
				}
				for _, line := range strings.Split(string(statusBytes), "\n") {
					if strings.HasPrefix(line, "PPid:") {
						fields := strings.Fields(line)
						if len(fields) >= 2 {
							if ppid, pErr := strconv.Atoi(fields[1]); pErr == nil && ppid == parentPID {
								seen[pid] = true
							}
						}
						break
					}
				}
			}
		} else if !readAnyTask {
			return nil, fmt.Sprintf("não foi possível ler %s para enumerar processos filhos: %v", procRoot, err), false
		}
	}

	if len(seen) == 0 {
		return nil, "", true
	}
	out := make([]int, 0, len(seen))
	for pid := range seen {
		out = append(out, pid)
	}
	sort.Ints(out)
	return out, "", true
}

func formatCmdline(raw []byte) string {
	parts := strings.Split(strings.TrimRight(string(raw), "\x00"), "\x00")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " ")
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		h := int(d.Hours())
		m := int(d.Minutes()) % 60
		if m == 0 {
			return fmt.Sprintf("%dh", h)
		}
		return fmt.Sprintf("%dh%dm", h, m)
	default:
		days := int(d.Hours()) / 24
		h := int(d.Hours()) % 24
		if h == 0 {
			return fmt.Sprintf("%dd", days)
		}
		return fmt.Sprintf("%dd%dh", days, h)
	}
}
