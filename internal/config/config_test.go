package config

import (
	"path/filepath"
	"testing"
)

func TestConfigLoadSaveToggle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "porthavn", "config.json")
	cfg := LoadFrom(path)
	if len(cfg.PinnedPorts) != 0 {
		t.Fatalf("expected empty default config, got %+v", cfg)
	}

	if !cfg.TogglePinned(5432) {
		t.Fatal("expected 5432 to become pinned")
	}
	if !cfg.TogglePinned(3000) {
		t.Fatal("expected 3000 to become pinned")
	}
	if err := SaveTo(path, cfg); err != nil {
		t.Fatalf("SaveTo failed: %v", err)
	}

	reloaded := LoadFrom(path)
	if len(reloaded.PinnedPorts) != 2 || reloaded.PinnedPorts[0] != 3000 || reloaded.PinnedPorts[1] != 5432 {
		t.Fatalf("unexpected reloaded ports: %+v", reloaded.PinnedPorts)
	}

	if reloaded.TogglePinned(3000) {
		t.Fatal("expected 3000 to become unpinned")
	}
	if len(reloaded.PinnedPorts) != 1 || reloaded.PinnedPorts[0] != 5432 {
		t.Fatalf("unexpected ports after toggle off: %+v", reloaded.PinnedPorts)
	}
}

func TestConfigThemePersistenceAndFallback(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "porthavn", "config.json")
	yggPath := filepath.Join(tmp, "ygg", "config.json")

	// Empty config falls back to Ygg config when present, else DefaultTheme.
	if got := ResolveThemeWithFallback("", yggPath); got != DefaultTheme {
		t.Fatalf("expected default theme %q, got %q", DefaultTheme, got)
	}
	if err := SaveTo(yggPath, Config{Theme: "tokyo-night"}); err != nil {
		t.Fatalf("save ygg config failed: %v", err)
	}
	if got := ResolveThemeWithFallback("", yggPath); got != "tokyo-night" {
		t.Fatalf("expected fallback theme 'tokyo-night', got %q", got)
	}
	// Explicit PortHavn theme overrides Ygg fallback and preserves pinned ports.
	cfg := Config{PinnedPorts: []int{3000, 5432}, Theme: "dracula"}
	if err := SaveTo(path, cfg); err != nil {
		t.Fatalf("SaveTo failed: %v", err)
	}
	reloaded := LoadFrom(path)
	if reloaded.Theme != "dracula" || len(reloaded.PinnedPorts) != 2 {
		t.Fatalf("unexpected reloaded config: %+v", reloaded)
	}
	if got := ResolveThemeWithFallback(reloaded.Theme, yggPath); got != "dracula" {
		t.Fatalf("expected 'dracula', got %q", got)
	}
}
