package ports

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/FelipeSrutkoske/PortHavn/internal/model"
)

var ssUserRe = regexp.MustCompile(`\("([^"]+)",pid=(\d+),fd=\d+\)`)

// ParseSS parses output from `ss -H -tulpn`.
func ParseSS(output string) []model.PortEntry {
	lines := strings.Split(output, "\n")
	entries := make([]model.PortEntry, 0, len(lines))
	seen := make(map[string]int)

	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}

		protoStr := strings.ToLower(fields[0])
		var proto model.Protocol
		switch {
		case strings.HasPrefix(protoStr, "tcp"):
			proto = model.ProtoTCP
		case strings.HasPrefix(protoStr, "udp"):
			proto = model.ProtoUDP
		default:
			continue
		}

		state := strings.ToUpper(fields[1])
		if proto == model.ProtoTCP && state != "LISTEN" {
			continue
		}
		if proto == model.ProtoUDP && state != "UNCONN" && state != "LISTEN" {
			continue
		}

		addr, port, ok := parseHostPort(fields[4])
		if !ok || port <= 0 {
			continue
		}

		procName := ""
		pid := 0
		var extraPIDs []int
		if len(fields) >= 7 {
			processBlob := strings.Join(fields[6:], " ")
			matches := ssUserRe.FindAllStringSubmatch(processBlob, -1)
			seenPID := make(map[int]bool)
			for _, m := range matches {
				p, err := strconv.Atoi(m[2])
				if err != nil || p <= 0 || seenPID[p] {
					continue
				}
				seenPID[p] = true
				if pid == 0 {
					pid = p
					procName = m[1]
				} else {
					extraPIDs = append(extraPIDs, p)
				}
			}
		}

		entry := model.PortEntry{
			Port:     port,
			Protocol: proto,
			Address:  addr,
			State:    state,
			Process: model.ProcessInfo{
				PID:     pid,
				Name:    procName,
				Unknown: pid == 0,
			},
			ExtraPIDs: extraPIDs,
		}

		key := entry.Key()
		if idx, exists := seen[key]; exists {
			if entry.Process.PID > 0 && entries[idx].Process.PID == 0 {
				entries[idx] = entry
			}
			continue
		}
		seen[key] = len(entries)
		entries = append(entries, entry)
	}

	return entries
}

// parseHostPort splits addresses like "127.0.0.1:3000", "0.0.0.0:80", "[::]:5432", "*:3000", "[::1%lo]:53".
func parseHostPort(s string) (string, int, bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.Contains(s, "->") {
		return "", 0, false
	}
	lastColon := strings.LastIndex(s, ":")
	if lastColon == -1 || lastColon == len(s)-1 {
		return "", 0, false
	}
	host := s[:lastColon]
	portStr := s[lastColon+1:]
	if portStr == "*" {
		return "", 0, false
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		return "", 0, false
	}
	// Strip IPv6 brackets and interface zone like %lo or %eth0
	host = strings.TrimPrefix(host, "[")
	host = strings.TrimSuffix(host, "]")
	if zone := strings.Index(host, "%"); zone != -1 {
		host = host[:zone]
	}
	if host == "" {
		host = "*"
	}
	return host, port, true
}
