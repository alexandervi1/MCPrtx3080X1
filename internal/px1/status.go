//go:build windows

package px1

import (
	"sort"
	"strconv"

	"github.com/alexandervi1/MCPrtx3080X1/internal/config"
)

// Status is the full payload of the px1_status tool.
type Status struct {
	ProcessInfo
	InstallDir       string            `json:"install_dir"`
	ConfigPath       string            `json:"config_path"`
	ProfileHotkeys   map[string]string `json:"profile_hotkeys"`
	PX1Hotkeys       map[string]bool   `json:"px1_hotkeys"`
	PX1HotkeyDetails map[string]string `json:"px1_hotkey_details"`
	PX1UserConfig    *string           `json:"px1_user_config"`
	PX1Profiles      []Profile         `json:"px1_profiles"`
	HotkeysReady     *bool             `json:"hotkeys_ready"`
	ReadyProfiles    []string          `json:"ready_profiles"`
	MissingHotkeys   []string          `json:"missing_hotkeys"`
	Note             string            `json:"note"`
}

const statusNote = "Precision X1 has no public API; this server does not write the V/F curve. " +
	"It sends keys to PX1's low-level keyboard hook, so the profile needs a hotkey " +
	"assigned inside Precision X1 (Settings > Hotkeys)."

// GetStatus combines process state with the real user.config state.
func GetStatus(cfg config.Config, configPath string) Status {
	info := GetProcessInfo(cfg.PrecisionX1.Exe)
	settings := Read(cfg.PrecisionX1.UserConfigPath)

	status := Status{
		ProcessInfo:      info,
		InstallDir:       cfg.PrecisionX1.InstallDir,
		ConfigPath:       configPath,
		ProfileHotkeys:   cfg.PrecisionX1.ProfileHotkeys,
		PX1Hotkeys:       settings.Hotkeys,
		PX1HotkeyDetails: settings.HotkeyDetails,
		PX1Profiles:      settings.Profiles,
		ReadyProfiles:    []string{},
		MissingHotkeys:   []string{},
		Note:             statusNote,
	}
	if settings.Path != "" {
		status.PX1UserConfig = &settings.Path
	}

	slots := CodedSlots(cfg.PrecisionX1.ProfileHotkeys)
	for _, slot := range slots {
		if settings.Found && settings.Hotkeys[slot] {
			status.ReadyProfiles = append(status.ReadyProfiles, slot)
		}
		if !settings.Found || !settings.Hotkeys[slot] {
			status.MissingHotkeys = append(status.MissingHotkeys, slot)
		}
	}
	if settings.Found {
		ready := len(status.MissingHotkeys) == 0
		status.HotkeysReady = &ready
	}

	return status
}

// CodedSlots returns the configured slots ordered numerically (0-9).
func CodedSlots(hotkeys map[string]string) []string {
	slots := make([]string, 0, len(hotkeys))
	for slot := range hotkeys {
		slots = append(slots, slot)
	}
	sort.Slice(slots, func(i, j int) bool {
		left, leftErr := strconv.Atoi(slots[i])
		right, rightErr := strconv.Atoi(slots[j])
		if leftErr == nil && rightErr == nil {
			return left < right
		}
		return slots[i] < slots[j]
	})
	return slots
}
