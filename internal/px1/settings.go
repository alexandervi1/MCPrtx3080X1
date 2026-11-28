package px1

import (
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Settings is the state read from Precision X1's ClickOnce user.config.
type Settings struct {
	Found         bool              `json:"found"`
	Path          string            `json:"path"`
	Hotkeys       map[string]bool   `json:"hotkeys"`
	HotkeyDetails map[string]string `json:"hotkey_details"`
	Profiles      []Profile         `json:"profiles"`
	Error         string            `json:"error,omitempty"`
}

// Profile is one saved GPU profile slot.
type Profile struct {
	Index             int64   `json:"index"`
	PowerTargetPct    float64 `json:"power_target_pct"`
	TempTargetC       float64 `json:"temp_target_c"`
	VoltageControlPct float64 `json:"voltage_control_pct"`
	ClockOffsetMHz    float64 `json:"clock_offset_mhz"`
	MemoryOffsetMHz   float64 `json:"memory_offset_mhz"`
	Fan0Auto          bool    `json:"fan0_auto"`
	Fan0SpeedPct      float64 `json:"fan0_speed_pct"`
}

type userConfigXML struct {
	Settings []settingXML `xml:"userSettings>PX18.Properties.Settings>setting"`
}

type settingXML struct {
	Name  string `xml:"name,attr"`
	Value struct {
		Inner string `xml:",innerxml"`
	} `xml:"value"`
}

type vgaProfilesXML struct {
	Groups []profileGroupXML `xml:"VgaProfiles>Items>GpuProfiles"`
}

type profileGroupXML struct {
	Index uint32          `xml:"index"`
	Items []gpuProfileXML `xml:"Items>GpuProfile"`
}

type gpuProfileXML struct {
	PowerTarget    string `xml:"PowerTarget"`
	TempTarget     string `xml:"GpuTempTarget"`
	VoltageControl string `xml:"GpuVoltageControlPercent"`
	ClockOffset    string `xml:"GpuClockOffset"`
	MemoryOffset   string `xml:"MemoryClockOffset"`
	Fan0Auto       string `xml:"GpuFan0SpeedAuto"`
	Fan0Speed      string `xml:"GpuFan0Speed"`
}

// FindUserConfig locates Precision X1's user.config. override wins; otherwise
// it scans %LOCALAPPDATA%\EVGA_Co.,_Ltd for the most recently written file.
func FindUserConfig(override string) string {
	if override != "" {
		return override
	}
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return ""
	}
	base := filepath.Join(local, "EVGA_Co.,_Ltd")
	entries, err := os.ReadDir(base)
	if err != nil {
		return ""
	}

	var best string
	var bestTime int64 = -1
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "PrecisionX_x64.exe_Url_") {
			continue
		}
		appDir := filepath.Join(base, entry.Name())
		versions, err := os.ReadDir(appDir)
		if err != nil {
			continue
		}
		for _, version := range versions {
			if !version.IsDir() {
				continue
			}
			candidate := filepath.Join(appDir, version.Name(), "user.config")
			info, err := os.Stat(candidate)
			if err != nil {
				continue
			}
			if info.ModTime().UnixNano() > bestTime {
				best = candidate
				bestTime = info.ModTime().UnixNano()
			}
		}
	}
	return best
}

// Read loads user.config. A missing or unreadable file yields Found=false and
// empty maps, never an error, so tools can report the situation.
func Read(override string) Settings {
	settings := Settings{
		Hotkeys:       emptyHotkeys(),
		HotkeyDetails: emptyDetails(),
		Profiles:      []Profile{},
	}

	path := FindUserConfig(override)
	if path == "" {
		return settings
	}
	settings.Path = path

	data, err := os.ReadFile(path)
	if err != nil {
		settings.Error = err.Error()
		return settings
	}
	hotkeys, details, profiles, err := ParseUserConfig(data)
	settings.Hotkeys = hotkeys
	settings.HotkeyDetails = details
	settings.Profiles = profiles
	if err != nil {
		settings.Error = err.Error()
		return settings
	}
	settings.Found = true
	return settings
}

// ParseUserConfig extracts profile hotkeys and saved profiles from user.config.
func ParseUserConfig(data []byte) (map[string]bool, map[string]string, []Profile, error) {
	var doc userConfigXML
	if err := xml.Unmarshal(data, &doc); err != nil {
		return emptyHotkeys(), emptyDetails(), []Profile{}, err
	}

	hotkeys := emptyHotkeys()
	details := emptyDetails()
	profiles := []Profile{}
	var vgaInner string

	for _, setting := range doc.Settings {
		if strings.HasPrefix(setting.Name, "Profile_Hotkey") {
			slot := strings.TrimPrefix(setting.Name, "Profile_Hotkey")
			raw := strings.TrimSpace(setting.Value.Inner)
			hotkeys[slot] = raw != ""
			details[slot] = raw
		}
		if setting.Name == "VgaProfiles" {
			vgaInner = setting.Value.Inner
		}
	}

	if strings.TrimSpace(vgaInner) != "" {
		var vga vgaProfilesXML
		if err := xml.Unmarshal([]byte("<root>"+vgaInner+"</root>"), &vga); err != nil {
			return hotkeys, details, profiles, fmt.Errorf("parse VgaProfiles: %w", err)
		}
		for _, group := range vga.Groups {
			if len(group.Items) == 0 {
				continue
			}
			item := group.Items[0]
			index := int64(group.Index)
			if group.Index == math.MaxUint32 {
				index = -1
			}
			profiles = append(profiles, Profile{
				Index:             index,
				PowerTargetPct:    parseFloat(item.PowerTarget),
				TempTargetC:       parseFloat(item.TempTarget),
				VoltageControlPct: parseFloat(item.VoltageControl),
				ClockOffsetMHz:    parseFloat(item.ClockOffset),
				MemoryOffsetMHz:   parseFloat(item.MemoryOffset),
				Fan0Auto:          strings.EqualFold(strings.TrimSpace(item.Fan0Auto), "true"),
				Fan0SpeedPct:      parseFloat(item.Fan0Speed),
			})
		}
	}

	return hotkeys, details, profiles, nil
}

// SlotReadiness splits configured slots into assigned and missing. When
// user.config was not found, both lists are empty because readiness is unknown.
func SlotReadiness(settings Settings, slots []string) (ready, missing []string) {
	ready = []string{}
	missing = []string{}
	if !settings.Found {
		return ready, missing
	}
	for _, slot := range slots {
		if settings.Hotkeys[slot] {
			ready = append(ready, slot)
		} else {
			missing = append(missing, slot)
		}
	}
	return ready, missing
}

func emptyHotkeys() map[string]bool {
	hotkeys := make(map[string]bool, 10)
	for i := 0; i <= 9; i++ {
		hotkeys[strconv.Itoa(i)] = false
	}
	return hotkeys
}

func emptyDetails() map[string]string {
	details := make(map[string]string, 10)
	for i := 0; i <= 9; i++ {
		details[strconv.Itoa(i)] = ""
	}
	return details
}

func parseFloat(value string) float64 {
	number, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return 0
	}
	return number
}
