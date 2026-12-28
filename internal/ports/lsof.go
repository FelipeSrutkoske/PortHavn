package ports

import (
	"strconv"
	"strings"

	"github.com/FelipeSrutkoske/PortHavn/internal/model"
)

// ParseLsof parses output from `lsof -nP -iTCP -sTCP:LISTEN -iUDP`.
func ParseLsof(output string) []model.PortEntry {
	lines := strings.Split(output, "\n")
	entries := make([]model.PortEntry, 0, len(lines))
	seen := make(map[string]bool)

	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || (i == 0 && strings.HasPrefix(line, "COMMAND")) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 9 {
			continue
		}

		procName := fields[0]
		pid, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}
		user := fields[2]
		protoStr := strings.ToLower(fields[7])
		var proto model.Protocol
		switch protoStr {
		case "tcp":
			proto = model.ProtoTCP
		case "udp":
			proto = model.ProtoUDP
		default:
			continue
		}

		nameField := fields[8]
		state := "LISTEN"
		if proto == model.ProtoUDP {
			state = "UNCONN"
		}
		if len(fields) >= 10 && strings.HasPrefix(fields[9], "(") {
			state = strings.Trim(fields[9], "()")
		}
		if proto == model.ProtoTCP && state != "LISTEN" {
			continue
		}

		localField, _, _ := strings.Cut(nameField, "->")
		addr, port, ok := parseHostPort(localField)
		if !ok {
			continue
		}

		entry := model.PortEntry{
			Port:     port,
			Protocol: proto,
			Address:  addr,
			State:    strings.ToUpper(state),
			Process: model.ProcessInfo{
				PID:  pid,
				Name: procName,
				User: user,
			},
		}
		key := entry.Key()
		if seen[key] {
			continue
		}
		seen[key] = true
		entries = append(entries, entry)
	}

	return entries
}
