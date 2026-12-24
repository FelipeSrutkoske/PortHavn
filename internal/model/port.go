package model

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

// Protocol represents a transport protocol.
type Protocol string

const (
	ProtoTCP Protocol = "tcp"
	ProtoUDP Protocol = "udp"
)

// Category classifies a listening port for quick filtering.
type Category string

const (
	CatAll    Category = "all"
	CatDev    Category = "dev"
	CatDocker Category = "docker"
	CatInfra  Category = "infra"
	CatSystem Category = "system"
	CatPinned Category = "pinned"
	CatTCP    Category = "tcp"
	CatUDP    Category = "udp"
)

// SortMode controls table ordering.
type SortMode int

const (
	SortRelevance SortMode = iota
	SortPort
	SortPID
	SortProcess
	SortMemory
	SortUptime
)

func (s SortMode) Label() string {
	switch s {
	case SortRelevance:
		return "DESTAQUE"
	case SortPort:
		return "PORTA"
	case SortPID:
		return "PID"
	case SortProcess:
		return "PROCESSO"
	case SortMemory:
		return "MEM"
	case SortUptime:
		return "UPTIME"
	default:
		return "DESTAQUE"
	}
}

func (s SortMode) Next() SortMode {
	return (s + 1) % 6
}

// ContainerInfo holds Docker/Podman metadata when a port belongs to a container.
type ContainerInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Image   string `json:"image"`
	Status  string `json:"status"`
	Project string `json:"project,omitempty"`
	Service string `json:"service,omitempty"`
	Runtime string `json:"runtime"` // "docker" or "podman"
}

// ProcessInfo holds OS process details enriched from /proc.
type ProcessInfo struct {
	PID        int      `json:"pid"`
	PPID       int      `json:"ppid,omitempty"`
	Name       string   `json:"name"`
	ParentName string   `json:"parent_name,omitempty"`
	User       string   `json:"user,omitempty"`
	Cmdline    string   `json:"cmdline,omitempty"`
	CWD        string   `json:"cwd,omitempty"`
	Exe        string   `json:"exe,omitempty"`
	MemoryKB   int64    `json:"memory_kb,omitempty"`
	Uptime     string   `json:"uptime,omitempty"`
	StartTime  int64    `json:"start_time_unix,omitempty"`
	StartID    string   `json:"start_id,omitempty"`
	Children   []int    `json:"children,omitempty"`
	Unknown    bool     `json:"unknown,omitempty"`
	IsSystem   bool     `json:"is_system,omitempty"`
	DangerWhy  string   `json:"danger_reason,omitempty"`
}

// PortEntry represents a single listening socket enriched with process/container info.
type PortEntry struct {
	Port        int            `json:"port"`
	Protocol    Protocol       `json:"protocol"`
	Address     string         `json:"address"`
	State       string         `json:"state"`
	Service     string         `json:"service,omitempty"`
	Description string         `json:"description,omitempty"`
	ProjectHint string         `json:"project_hint,omitempty"`
	Category    Category       `json:"category"`
	Process             ProcessInfo      `json:"process"`
	Container           *ContainerInfo   `json:"container,omitempty"`
	ContainerAmbiguous  bool             `json:"container_ambiguous,omitempty"`
	ContainerCandidates []*ContainerInfo `json:"container_candidates,omitempty"`
	Pinned              bool             `json:"pinned,omitempty"`
	IsNew               bool             `json:"-"`
	ExtraPIDs           []int            `json:"extra_pids,omitempty"`
}

// AllPIDs returns all unique positive PIDs associated with this socket, primary first.
func (p PortEntry) AllPIDs() []int {
	seen := make(map[int]bool, 1+len(p.ExtraPIDs))
	out := make([]int, 0, 1+len(p.ExtraPIDs))
	if p.Process.PID > 0 {
		seen[p.Process.PID] = true
		out = append(out, p.Process.PID)
	}
	for _, pid := range p.ExtraPIDs {
		if pid > 0 && !seen[pid] {
			seen[pid] = true
			out = append(out, pid)
		}
	}
	return out
}

// Key uniquely identifies a listening port slot.
func (p PortEntry) Key() string {
	return fmt.Sprintf("%s:%d:%s:%d", p.Protocol, p.Port, p.Address, p.Process.PID)
}

// DisplayName returns the most useful human label for the owner of this port.
func (p PortEntry) DisplayName() string {
	if p.Container != nil && p.Container.Name != "" {
		return p.Container.Name
	}
	if p.Process.Name != "" {
		return p.Process.Name
	}
	if p.Service != "" {
		return p.Service + " (sistema)"
	}
	return "sistema (sem sudo)"
}

func normalizeAddr(addr string) string {
	s := strings.TrimSpace(addr)
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	if zone := strings.Index(s, "%"); zone != -1 {
		s = s[:zone]
	}
	if s == "" || s == "*" {
		return "*"
	}
	if parsed, err := netip.ParseAddr(s); err == nil {
		return parsed.Unmap().String()
	}
	return strings.ToLower(s)
}

// Exposure returns a short human label describing how reachable the socket is.
func (p PortEntry) Exposure() string {
	if p.IsWildcard() {
		return "rede"
	}
	norm := normalizeAddr(p.Address)
	if parsed, err := netip.ParseAddr(norm); err == nil && parsed.IsLoopback() {
		return "local"
	}
	if strings.HasPrefix(norm, "127.") || norm == "::1" {
		return "local"
	}
	return "privado"
}

// CategoryLabel returns a concise label for the entry's classification.
func (p PortEntry) CategoryLabel() string {
	if p.Container != nil || p.ContainerAmbiguous {
		return "docker"
	}
	switch p.Category {
	case CatDev:
		return "dev"
	case CatDocker:
		return "docker"
	case CatInfra:
		return "infra"
	default:
		return "sys"
	}
}

// WhatLabel produces a concise, human-first description shared by CLI and TUI tables.
func (p PortEntry) WhatLabel() string {
	if p.Container != nil {
		if p.Service != "" && p.Service != "Docker" {
			return fmt.Sprintf("%s · %s", p.Container.Name, p.Service)
		}
		return p.Container.Name
	}
	if p.ContainerAmbiguous {
		if p.Service != "" && p.Service != "Docker" {
			return fmt.Sprintf("%s · container ambíguo", p.Service)
		}
		return "container ambíguo"
	}
	if p.Service != "" && p.ProjectHint != "" && p.Category == CatDev {
		return fmt.Sprintf("%s · %s", p.Service, p.ProjectHint)
	}
	if p.Service != "" {
		if p.Process.Unknown {
			return p.Service + " (sistema)"
		}
		return p.Service
	}
	if p.Process.Name != "" {
		if p.ProjectHint != "" && p.Category == CatDev {
			return fmt.Sprintf("%s · %s", p.Process.Name, p.ProjectHint)
		}
		return p.Process.Name
	}
	return "sistema (sem sudo)"
}

// CategoryRank returns ordering priority for relevance sorting.
func (p PortEntry) CategoryRank() int {
	if p.Pinned {
		return 0
	}
	switch p.Category {
	case CatDev:
		return 1
	case CatDocker:
		return 2
	case CatInfra:
		return 3
	default:
		return 4
	}
}

// IsWildcard reports whether the socket is exposed beyond loopback.
func (p PortEntry) IsWildcard() bool {
	norm := normalizeAddr(p.Address)
	return norm == "0.0.0.0" || norm == "::" || norm == "*"
}

// URL returns a clickable local URL hint suited to the socket protocol and service.
func (p PortEntry) URL() string {
	if p.Protocol == ProtoUDP {
		return fmt.Sprintf("udp://localhost:%d", p.Port)
	}
	switch p.Port {
	case 22:
		return fmt.Sprintf("ssh://localhost:%d", p.Port)
	case 5432, 5433, 54322:
		return fmt.Sprintf("postgres://localhost:%d", p.Port)
	case 3306:
		return fmt.Sprintf("mysql://localhost:%d", p.Port)
	case 6379, 6380:
		return fmt.Sprintf("redis://localhost:%d", p.Port)
	case 27017:
		return fmt.Sprintf("mongodb://localhost:%d", p.Port)
	case 5672:
		return fmt.Sprintf("amqp://localhost:%d", p.Port)
	case 443, 8443:
		return fmt.Sprintf("https://localhost:%d", p.Port)
	}
	if (p.Category == CatInfra || p.Category == CatSystem) && !isLikelyWebPort(p.Port) {
		return fmt.Sprintf("tcp://localhost:%d", p.Port)
	}
	return fmt.Sprintf("http://localhost:%d", p.Port)
}

func isLikelyWebPort(port int) bool {
	switch port {
	case 80, 443, 2019, 6333, 7700, 8025, 8080, 8123, 8200, 8384, 8443, 9001, 9090, 9200, 11434, 15672, 54321:
		return true
	}
	return port >= 3000 && port <= 3999
}

// MatchesQuery reports whether the entry matches a case-insensitive search query.
func (p PortEntry) MatchesQuery(q string) bool {
	q = strings.TrimSpace(strings.ToLower(q))
	if q == "" {
		return true
	}
	portStr := strconv.Itoa(p.Port)
	pidStr := ""
	if p.Process.PID > 0 {
		pidStr = strconv.Itoa(p.Process.PID)
	}
	fields := []string{
		portStr,
		pidStr,
		string(p.Protocol),
		p.Address,
		p.Exposure(),
		p.CategoryLabel(),
		p.Service,
		p.Description,
		p.ProjectHint,
		p.Process.Name,
		p.Process.Cmdline,
		p.Process.CWD,
		p.Process.User,
	}
	for _, ep := range p.ExtraPIDs {
		if ep > 0 {
			fields = append(fields, strconv.Itoa(ep))
		}
	}
	if p.Container != nil {
		fields = append(fields, p.Container.Name, p.Container.ID, p.Container.Image, p.Container.Project, p.Container.Service)
	}
	for _, c := range p.ContainerCandidates {
		if c != nil {
			fields = append(fields, c.Name, c.ID, c.Image)
		}
	}
	for _, f := range fields {
		if f != "" && strings.Contains(strings.ToLower(f), q) {
			return true
		}
	}
	return false
}

// Snapshot is a point-in-time view of listening ports.
type Snapshot struct {
	Entries   []PortEntry `json:"entries"`
	Source    string      `json:"source"` // "ss" or "lsof"
	Timestamp time.Time   `json:"timestamp"`
	Warning   string      `json:"warning,omitempty"`
}

// KillResult summarizes an attempt to stop a process or container holding a port.
type KillResult struct {
	Port          int    `json:"port"`
	PID           int    `json:"pid,omitempty"`
	ContainerName string `json:"container_name,omitempty"`
	Signal        string `json:"signal"`
	Tree          bool   `json:"tree,omitempty"`
	TreePIDs      []int  `json:"tree_pids,omitempty"`
	Released      bool   `json:"released"`
	State         string `json:"state,omitempty"` // "free", "occupied", "indeterminate", "changed", "blocked"
	Changed       bool   `json:"changed,omitempty"`
	Error         string `json:"error,omitempty"`
	Warning       string `json:"warning,omitempty"`
	Message       string `json:"message"`
}

// FormatMemory formats memory in KB into a compact human string.
func FormatMemory(kb int64) string {
	if kb <= 0 {
		return "-"
	}
	if kb >= 1024*1024 {
		return fmt.Sprintf("%.1fG", float64(kb)/(1024*1024))
	}
	if kb >= 1024 {
		return fmt.Sprintf("%.0fM", float64(kb)/1024)
	}
	return fmt.Sprintf("%dK", kb)
}
