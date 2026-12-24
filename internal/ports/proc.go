package ports

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gatewatch/internal/model"
)

// EnrichFromProc enriches ProcessInfo using Linux /proc/<pid> files.
func EnrichFromProc(p *model.ProcessInfo) {
	if p == nil || p.PID <= 0 {
		return
	}
	base := filepath.Join("/proc", strconv.Itoa(p.PID))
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
		if parentComm, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(p.PPID), "comm")); err == nil {
			p.ParentName = strings.TrimSpace(string(parentComm))
		}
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

// FindChildPIDs returns direct child PIDs of parentPID from /proc.
func FindChildPIDs(parentPID int) []int {
	if parentPID <= 0 {
		return nil
	}
	// Fast path: Linux exposes direct children per task.
	childrenPath := filepath.Join("/proc", strconv.Itoa(parentPID), "task", strconv.Itoa(parentPID), "children")
	if data, err := os.ReadFile(childrenPath); err == nil {
		fields := strings.Fields(string(data))
		out := make([]int, 0, len(fields))
		for _, f := range fields {
			if pid, err := strconv.Atoi(f); err == nil && pid > 0 {
				out = append(out, pid)
			}
		}
		return out
	}

	// Fallback: scan /proc/*/stat for PPID match.
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var out []int
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 || pid == parentPID {
			continue
		}
		statusBytes, err := os.ReadFile(filepath.Join("/proc", e.Name(), "status"))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(statusBytes), "\n") {
			if strings.HasPrefix(line, "PPid:") {
				fields := strings.Fields(line)
				if len(fields) >= 2 {
					if ppid, err := strconv.Atoi(fields[1]); err == nil && ppid == parentPID {
						out = append(out, pid)
					}
				}
				break
			}
		}
	}
	return out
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
