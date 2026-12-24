package config

import (
	"path/filepath"
	"testing"
)

func TestConfigLoadSaveToggle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gatewatch", "config.json")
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
