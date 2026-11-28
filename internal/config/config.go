package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
)

const EnvConfigPath = "PX1_MCP_CONFIG"

// Config mirrors px1-mcp.config.json.
type Config struct {
	PrecisionX1 PrecisionX1 `json:"precisionX1"`
}

type PrecisionX1 struct {
	InstallDir     string            `json:"installDir"`
	Exe            string            `json:"exe"`
	UserConfigPath string            `json:"userConfigPath"`
	ProfileHotkeys map[string]string `json:"profileHotkeys"`
}

// Default returns the same defaults as the original Node implementation.
func Default() Config {
	hotkeys := make(map[string]string, 10)
	for i := 0; i <= 9; i++ {
		hotkeys[string(rune('0'+i))] = "ctrl+alt+" + string(rune('0'+i))
	}
	return Config{PrecisionX1: PrecisionX1{
		InstallDir:     `C:\Program Files\EVGA\Precision X1`,
		Exe:            `C:\Program Files\EVGA\Precision X1\PrecisionX_x64.exe`,
		UserConfigPath: "",
		ProfileHotkeys: hotkeys,
	}}
}

// DefaultPath resolves the config file: PX1_MCP_CONFIG, the executable
// directory, then the current working directory.
func DefaultPath() string {
	if path := os.Getenv(EnvConfigPath); path != "" {
		return path
	}
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "px1-mcp.config.json")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		return filepath.Join(cwd, "px1-mcp.config.json")
	}
	return "px1-mcp.config.json"
}

// Load reads path over the defaults. A missing or invalid file returns the
// defaults; invalid files are logged to stderr, like the Node implementation.
// A present profileHotkeys map replaces the default map entirely.
func Load(path string) Config {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("px1-mcp: cannot read config %s: %v", path, err)
		}
		return cfg
	}

	var parsed struct {
		PrecisionX1 *struct {
			InstallDir     *string            `json:"installDir"`
			Exe            *string            `json:"exe"`
			UserConfigPath *string            `json:"userConfigPath"`
			ProfileHotkeys *map[string]string `json:"profileHotkeys"`
		} `json:"precisionX1"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		log.Printf("px1-mcp: invalid config %s: %v", path, err)
		return Default()
	}
	if parsed.PrecisionX1 == nil {
		return cfg
	}

	px := parsed.PrecisionX1
	if px.InstallDir != nil {
		cfg.PrecisionX1.InstallDir = *px.InstallDir
	}
	if px.Exe != nil {
		cfg.PrecisionX1.Exe = *px.Exe
	}
	if px.UserConfigPath != nil {
		cfg.PrecisionX1.UserConfigPath = *px.UserConfigPath
	}
	if px.ProfileHotkeys != nil {
		cfg.PrecisionX1.ProfileHotkeys = *px.ProfileHotkeys
	}
	return cfg
}
