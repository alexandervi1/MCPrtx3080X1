package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultProfileHotkeys(t *testing.T) {
	cfg := Default()
	if len(cfg.PrecisionX1.ProfileHotkeys) != 10 {
		t.Fatalf("default hotkeys = %d, want 10", len(cfg.PrecisionX1.ProfileHotkeys))
	}
	if got := cfg.PrecisionX1.ProfileHotkeys["0"]; got != "ctrl+alt+0" {
		t.Fatalf("slot 0 = %q, want ctrl+alt+0", got)
	}
	if got := cfg.PrecisionX1.ProfileHotkeys["9"]; got != "ctrl+alt+9" {
		t.Fatalf("slot 9 = %q, want ctrl+alt+9", got)
	}
}

func TestLoadMergesOverDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "px1-mcp.config.json")
	data := []byte(`{"precisionX1":{"profileHotkeys":{"1":"ctrl+shift+1"}}}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := Load(path)
	if cfg.PrecisionX1.InstallDir != Default().PrecisionX1.InstallDir {
		t.Fatalf("InstallDir lost its default: %q", cfg.PrecisionX1.InstallDir)
	}
	if got := cfg.PrecisionX1.ProfileHotkeys["1"]; got != "ctrl+shift+1" {
		t.Fatalf("slot 1 = %q, want ctrl+shift+1", got)
	}
	if len(cfg.PrecisionX1.ProfileHotkeys) != 1 {
		t.Fatalf("profileHotkeys = %v, want only the provided map", cfg.PrecisionX1.ProfileHotkeys)
	}
}

func TestLoadInvalidFallsBackToDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "px1-mcp.config.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := Load(path)
	if len(cfg.PrecisionX1.ProfileHotkeys) != 10 {
		t.Fatalf("invalid config did not fall back to defaults: %#v", cfg.PrecisionX1)
	}
}

func TestLoadMissingUsesDefaults(t *testing.T) {
	cfg := Load(filepath.Join(t.TempDir(), "absent.json"))
	if cfg.PrecisionX1.ProfileHotkeys["5"] != "ctrl+alt+5" {
		t.Fatalf("missing config did not use defaults: %#v", cfg.PrecisionX1)
	}
}
