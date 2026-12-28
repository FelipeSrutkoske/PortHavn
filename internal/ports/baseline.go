package ports

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/FelipeSrutkoske/PortHavn/internal/model"
)

// BaselineEntry summarizes a listening service slot saved for cross-session comparison.
type BaselineEntry struct {
	Protocol      model.Protocol `json:"protocol"`
	Port          int            `json:"port"`
	Address       string         `json:"address"`
	Addresses     []string       `json:"addresses"`
	Exposure      string         `json:"exposure"` // "local", "privado", "rede"
	Wildcard      bool           `json:"wildcard"`
	Service       string         `json:"service,omitempty"`
	ProcessName   string         `json:"process_name,omitempty"`
	ContainerName string         `json:"container_name,omitempty"`
	ContainerID   string         `json:"container_id,omitempty"`
}

// Baseline holds a saved local reference of listening ports for a project.
type Baseline struct {
	Project     string          `json:"project"`
	ProjectPath string          `json:"project_path,omitempty"`
	SavedAt     time.Time       `json:"saved_at"`
	Entries     []BaselineEntry `json:"entries"`
}

// ExposureChange records a change in bind address or exposure scope for the same (protocol, port).
type ExposureChange struct {
	Protocol        model.Protocol `json:"protocol"`
	Port            int            `json:"port"`
	Service         string         `json:"service,omitempty"`
	ProcessName     string         `json:"process_name,omitempty"`
	ContainerName   string         `json:"container_name,omitempty"`
	BeforeAddresses []string       `json:"before_addresses"`
	AfterAddresses  []string       `json:"after_addresses"`
	BeforeExposure  string         `json:"before_exposure"`
	AfterExposure   string         `json:"after_exposure"`
	Escalated       bool           `json:"escalated"`
	LocalToAll      bool           `json:"local_to_all"`
}

// BaselineDiff summarizes differences between a saved Baseline and the current scan.
type BaselineDiff struct {
	Project         string           `json:"project"`
	SavedAt         time.Time        `json:"saved_at"`
	ComparedAt      time.Time        `json:"compared_at"`
	Added           []BaselineEntry  `json:"added"`
	Removed         []BaselineEntry  `json:"removed"`
	ExposureChanges []ExposureChange `json:"exposure_changes"`
	Unchanged       int              `json:"unchanged"`
	HasChanges      bool             `json:"has_changes"`
	HasEscalation   bool             `json:"has_escalation"`
}

var nonSlugRe = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// BaselinePath returns the local baseline file path for a given project key.
func BaselinePath(projectKey string) string {
	key := strings.TrimSpace(projectKey)
	if key == "" {
		key = "default"
	}
	base := filepath.Base(key)
	slug := strings.Trim(nonSlugRe.ReplaceAllString(strings.ToLower(base), "-"), "-.")
	if slug == "" {
		slug = "project"
	}
	sum := sha256.Sum256([]byte(key))
	shortHash := hex.EncodeToString(sum[:4])
	dir := filepath.Join(os.TempDir(), "porthavn-baselines")
	if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
		dir = filepath.Join(cfgDir, "porthavn", "baselines")
	}
	return filepath.Join(dir, fmt.Sprintf("%s-%s.json", slug, shortHash))
}

// BuildBaseline converts a snapshot's entries into a normalized, deterministic Baseline.
func BuildBaseline(project, projectPath string, entries []model.PortEntry, now time.Time) Baseline {
	type groupKey struct {
		proto model.Protocol
		port  int
	}
	type groupAcc struct {
		proto         model.Protocol
		port          int
		addrs         map[string]bool
		exposure      string
		wildcard      bool
		service       string
		processName   string
		containerName string
		containerID   string
	}
	groups := make(map[groupKey]*groupAcc)
	for _, e := range entries {
		if e.Port <= 0 {
			continue
		}
		k := groupKey{proto: e.Protocol, port: e.Port}
		g, ok := groups[k]
		if !ok {
			g = &groupAcc{
				proto:    e.Protocol,
				port:     e.Port,
				addrs:    make(map[string]bool),
				exposure: "local",
			}
			groups[k] = g
		}
		norm := normalizeHostAddr(e.Address)
		g.addrs[norm] = true
		exp := classifyExposure(norm)
		if exposureRank(exp) > exposureRank(g.exposure) {
			g.exposure = exp
		}
		if isWildcardAddr(norm) {
			g.wildcard = true
		}
		if g.service == "" && e.Service != "" {
			g.service = e.Service
		}
		if g.processName == "" && e.Process.Name != "" {
			g.processName = e.Process.Name
		}
		if g.containerName == "" && e.Container != nil {
			g.containerName = e.Container.Name
			g.containerID = e.Container.ID
		}
	}

	out := make([]BaselineEntry, 0, len(groups))
	for _, g := range groups {
		addrs := make([]string, 0, len(g.addrs))
		for a := range g.addrs {
			addrs = append(addrs, a)
		}
		sort.Strings(addrs)
		primaryAddr := addrs[0]
		for _, a := range addrs {
			if classifyExposure(a) == g.exposure {
				primaryAddr = a
				break
			}
		}
		out = append(out, BaselineEntry{
			Protocol:      g.proto,
			Port:          g.port,
			Address:       primaryAddr,
			Addresses:     addrs,
			Exposure:      g.exposure,
			Wildcard:      g.wildcard,
			Service:       g.service,
			ProcessName:   g.processName,
			ContainerName: g.containerName,
			ContainerID:   g.containerID,
		})
	}
	sortBaselineEntries(out)
	return Baseline{
		Project:     project,
		ProjectPath: projectPath,
		SavedAt:     now.UTC(),
		Entries:     out,
	}
}

// DiffBaseline compares a saved Baseline against the current scan entries without mutating anything.
func DiffBaseline(base Baseline, currentEntries []model.PortEntry, now time.Time) BaselineDiff {
	cur := BuildBaseline(base.Project, base.ProjectPath, currentEntries, now)
	baseMap := make(map[string]BaselineEntry, len(base.Entries))
	for _, b := range base.Entries {
		key := string(b.Protocol) + ":" + strconv.Itoa(b.Port)
		baseMap[key] = normalizeBaselineEntry(b)
	}
	curMap := make(map[string]BaselineEntry, len(cur.Entries))
	for _, c := range cur.Entries {
		key := string(c.Protocol) + ":" + strconv.Itoa(c.Port)
		curMap[key] = normalizeBaselineEntry(c)
	}

	diff := BaselineDiff{
		Project:         base.Project,
		SavedAt:         base.SavedAt,
		ComparedAt:      now.UTC(),
		Added:           []BaselineEntry{},
		Removed:         []BaselineEntry{},
		ExposureChanges: []ExposureChange{},
	}

	for key, c := range curMap {
		b, ok := baseMap[key]
		if !ok {
			diff.Added = append(diff.Added, c)
			continue
		}
		if b.Exposure != c.Exposure {
			escalated := exposureRank(c.Exposure) > exposureRank(b.Exposure)
			localToAll := b.Exposure == "local" && c.Exposure == "rede"
			svc := c.Service
			if svc == "" {
				svc = b.Service
			}
			proc := c.ProcessName
			if proc == "" {
				proc = b.ProcessName
			}
			cname := c.ContainerName
			if cname == "" {
				cname = b.ContainerName
			}
			diff.ExposureChanges = append(diff.ExposureChanges, ExposureChange{
				Protocol:        c.Protocol,
				Port:            c.Port,
				Service:         svc,
				ProcessName:     proc,
				ContainerName:   cname,
				BeforeAddresses: b.Addresses,
				AfterAddresses:  c.Addresses,
				BeforeExposure:  b.Exposure,
				AfterExposure:   c.Exposure,
				Escalated:       escalated,
				LocalToAll:      localToAll,
			})
			if escalated {
				diff.HasEscalation = true
			}
			continue
		}
		diff.Unchanged++
	}
	for key, b := range baseMap {
		if _, ok := curMap[key]; !ok {
			diff.Removed = append(diff.Removed, b)
		}
	}

	sortBaselineEntries(diff.Added)
	sortBaselineEntries(diff.Removed)
	sort.Slice(diff.ExposureChanges, func(i, j int) bool {
		if diff.ExposureChanges[i].Port != diff.ExposureChanges[j].Port {
			return diff.ExposureChanges[i].Port < diff.ExposureChanges[j].Port
		}
		return diff.ExposureChanges[i].Protocol < diff.ExposureChanges[j].Protocol
	})
	diff.HasChanges = len(diff.Added) > 0 || len(diff.Removed) > 0 || len(diff.ExposureChanges) > 0
	return diff
}

// SaveBaselineTo persists a Baseline atomically via temp file + rename.
func SaveBaselineTo(path string, b Baseline) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, ".baseline-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return err
	}
	return nil
}

// LoadBaselineFrom reads and validates a saved Baseline file.
func LoadBaselineFrom(path string) (Baseline, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Baseline{}, fmt.Errorf("nenhuma referência salva em %s (execute 'porthavn diff save' primeiro)", path)
		}
		return Baseline{}, err
	}
	var b Baseline
	if err := json.Unmarshal(data, &b); err != nil {
		return Baseline{}, fmt.Errorf("referência inválida em %s: %w", path, err)
	}
	if b.Entries == nil {
		b.Entries = []BaselineEntry{}
	}
	for i := range b.Entries {
		b.Entries[i] = normalizeBaselineEntry(b.Entries[i])
	}
	return b, nil
}

// DeleteBaseline removes a saved Baseline file.
func DeleteBaseline(path string) error {
	if err := os.Remove(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("nenhuma referência encontrada em %s", path)
		}
		return err
	}
	return nil
}

func normalizeBaselineEntry(e BaselineEntry) BaselineEntry {
	if len(e.Addresses) == 0 && e.Address != "" {
		e.Addresses = []string{normalizeHostAddr(e.Address)}
	} else if len(e.Addresses) > 0 {
		seen := make(map[string]bool, len(e.Addresses))
		normed := make([]string, 0, len(e.Addresses))
		for _, a := range e.Addresses {
			n := normalizeHostAddr(a)
			if !seen[n] {
				seen[n] = true
				normed = append(normed, n)
			}
		}
		sort.Strings(normed)
		e.Addresses = normed
	}
	if e.Exposure == "" {
		exp := "local"
		for _, a := range e.Addresses {
			if ae := classifyExposure(a); exposureRank(ae) > exposureRank(exp) {
				exp = ae
			}
		}
		e.Exposure = exp
	}
	if e.Address == "" && len(e.Addresses) > 0 {
		e.Address = e.Addresses[0]
	}
	e.Wildcard = e.Exposure == "rede"
	return e
}

func classifyExposure(normAddr string) string {
	if isWildcardAddr(normAddr) {
		return "rede"
	}
	if parsed, err := netip.ParseAddr(normAddr); err == nil {
		if parsed.IsLoopback() {
			return "local"
		}
		return "privado"
	}
	if strings.HasPrefix(normAddr, "127.") || normAddr == "::1" {
		return "local"
	}
	return "privado"
}

func exposureRank(exp string) int {
	switch exp {
	case "local":
		return 1
	case "privado":
		return 2
	case "rede":
		return 3
	default:
		return 0
	}
}

func sortBaselineEntries(entries []BaselineEntry) {
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Port != entries[j].Port {
			return entries[i].Port < entries[j].Port
		}
		return entries[i].Protocol < entries[j].Protocol
	})
}
