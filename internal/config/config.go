package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const DefaultTheme = "charm"

// Config persists lightweight user preferences such as pinned ports and theme.
type Config struct {
	PinnedPorts []int  `json:"pinned_ports"`
	Theme       string `json:"theme,omitempty"`
}

// Path returns the default config file path.
func Path() string {
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		return filepath.Join(dir, "porthavn", "config.json")
	}
	return filepath.Join(os.TempDir(), "porthavn-config.json")
}

// Load reads config from disk, returning an empty config if missing.
func Load() Config {
	return LoadFrom(Path())
}

// LoadFrom reads config from a specific path.
func LoadFrom(path string) Config {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}
	}
	cfg.PinnedPorts = normalizePorts(cfg.PinnedPorts)
	return cfg
}

// Save writes config to the default path.
func Save(cfg Config) error {
	return SaveTo(Path(), cfg)
}

// SaveTo writes config atomically to a specific path via temp file + rename.
func SaveTo(path string, cfg Config) error {
	cfg.PinnedPorts = normalizePorts(cfg.PinnedPorts)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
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

// PinnedSet returns a lookup map of pinned ports.
func (c Config) PinnedSet() map[int]bool {
	set := make(map[int]bool, len(c.PinnedPorts))
	for _, p := range c.PinnedPorts {
		set[p] = true
	}
	return set
}

// TogglePinned adds or removes a port from PinnedPorts and returns true if now pinned.
func (c *Config) TogglePinned(port int) bool {
	if port <= 0 || port > 65535 {
		return false
	}
	for i, p := range c.PinnedPorts {
		if p == port {
			c.PinnedPorts = append(c.PinnedPorts[:i], c.PinnedPorts[i+1:]...)
			return false
		}
	}
	c.PinnedPorts = append(c.PinnedPorts, port)
	c.PinnedPorts = normalizePorts(c.PinnedPorts)
	return true
}

// ResolveTheme returns the effective theme ID using priority:
// configured theme -> Ygg config theme fallback -> DefaultTheme.
func ResolveTheme(configured string) string {
	if t := strings.TrimSpace(configured); t != "" {
		return t
	}
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		if t := readThemeField(filepath.Join(dir, "ygg", "config.json")); t != "" {
			return t
		}
	}
	return DefaultTheme
}

// ResolveThemeWithFallback resolves theme using an explicit fallback config path (for tests/custom setups).
func ResolveThemeWithFallback(configured, yggConfigPath string) string {
	if t := strings.TrimSpace(configured); t != "" {
		return t
	}
	if strings.TrimSpace(yggConfigPath) != "" {
		if t := readThemeField(yggConfigPath); t != "" {
			return t
		}
	}
	return DefaultTheme
}

func readThemeField(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var raw struct {
		Theme string `json:"theme"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return ""
	}
	return strings.TrimSpace(raw.Theme)
}

func normalizePorts(ports []int) []int {
	seen := make(map[int]bool, len(ports))
	out := make([]int, 0, len(ports))
	for _, p := range ports {
		if p <= 0 || p > 65535 || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	sort.Ints(out)
	return out
}
