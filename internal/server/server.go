//go:build windows

package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alexandervi1/MCPrtx3080X1/internal/config"
	"github.com/alexandervi1/MCPrtx3080X1/internal/gpu"
	"github.com/alexandervi1/MCPrtx3080X1/internal/hotkey"
	"github.com/alexandervi1/MCPrtx3080X1/internal/px1"
)

// Version is the MCP implementation version. Override at build time with:
//
//	-ldflags "-X github.com/alexandervi1/MCPrtx3080X1/internal/server.Version=vX.Y.Z"
var Version = "1.0.2"

// New builds the MCP server with the six px1 tools.
func New(cfg config.Config, configPath string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "px1-mcp", Version: Version}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "gpu_status",
		Title:       "GPU status",
		Description: "Read NVIDIA GPU telemetry: power draw/limit, clocks, temperature, fan, utilization and memory.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ any) (*mcp.CallToolResult, any, error) {
		status, err := gpu.ReadStatus(ctx)
		if err != nil {
			return failure(err), nil, nil
		}
		return textResult(status), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "gpu_throttle",
		Title:       "GPU throttle reasons",
		Description: "Read the active NVIDIA clock throttle reasons (power cap, thermal, idle, etc.).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ any) (*mcp.CallToolResult, any, error) {
		throttle, err := gpu.ReadThrottle(ctx)
		if err != nil {
			return failure(err), nil, nil
		}
		return textResult(throttle), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "px1_status",
		Title:       "Precision X1 status",
		Description: "Check Precision X1 install/run state, elevation, saved profiles and the hotkeys actually assigned inside Precision X1.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ any) (*mcp.CallToolResult, any, error) {
		return textResult(px1.GetStatus(cfg, configPath)), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "px1_profiles",
		Title:       "Precision X1 profiles",
		Description: "Read the profile slots and hotkey assignments stored in Precision X1's own user.config.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ any) (*mcp.CallToolResult, any, error) {
		return textResult(profilesPayload(cfg)), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "px1_hotkeys",
		Title:       "Precision X1 profile hotkeys",
		Description: "Compare the hotkeys this server sends with the hotkeys actually assigned inside Precision X1.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ any) (*mcp.CallToolResult, any, error) {
		return textResult(hotkeysPayload(cfg, configPath)), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "px1_apply_profile",
		Title:       "Apply Precision X1 profile",
		Description: "Send the configured Precision X1 profile hotkey. Requires confirm=true. The profile (including any undervolt curve) must already exist in Precision X1.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input applyInput) (*mcp.CallToolResult, any, error) {
		return applyProfile(ctx, cfg, configPath, input), nil, nil
	})

	return server
}

type applyInput struct {
	Profile int   `json:"profile" jsonschema:"Precision X1 profile slot 0-9"`
	Confirm *bool `json:"confirm,omitempty" jsonschema:"Set true to actually send the hotkey; false returns a dry-run warning"`
}

type applyPreflight struct {
	PX1Running         bool   `json:"px1_running"`
	PX1Elevated        *bool  `json:"px1_elevated"`
	ServerElevated     bool   `json:"server_elevated"`
	PX1HotkeyAssigned  *bool  `json:"px1_hotkey_assigned"`
	SavedProfiles      int    `json:"saved_profiles"`
	PX1UserConfigError string `json:"px1_user_config_error,omitempty"`
}

type dryRunResult struct {
	Applied   bool           `json:"applied"`
	DryRun    bool           `json:"dry_run"`
	Ready     bool           `json:"ready"`
	Profile   int            `json:"profile"`
	Hotkey    string         `json:"hotkey"`
	Preflight applyPreflight `json:"preflight"`
	Warning   string         `json:"warning"`
}

type sentKeys struct {
	Modifiers []uint16 `json:"modifiers"`
	VK        string   `json:"vk"`
}

type applyResult struct {
	HotkeySent        bool           `json:"hotkey_sent"`
	Applied           any            `json:"applied"`
	PowerLimitChanged bool           `json:"power_limit_changed"`
	Profile           int            `json:"profile"`
	Hotkey            string         `json:"hotkey"`
	Sent              sentKeys       `json:"sent"`
	Preflight         applyPreflight `json:"preflight"`
	GPUBefore         gpu.Snapshot   `json:"gpu_before"`
	GPUAfter          gpu.Snapshot   `json:"gpu_after"`
	Note              string         `json:"note"`
}

type profilesResult struct {
	Found            bool              `json:"found"`
	UserConfig       any               `json:"user_config"`
	Profiles         []px1.Profile     `json:"profiles"`
	PX1Hotkeys       map[string]bool   `json:"px1_hotkeys"`
	PX1HotkeyDetails map[string]string `json:"px1_hotkey_details"`
	MCPHotkeys       map[string]string `json:"mcp_hotkeys"`
	ReadyProfiles    []string          `json:"ready_profiles"`
	MissingHotkeys   []string          `json:"missing_hotkeys"`
	UserConfigError  string            `json:"px1_user_config_error,omitempty"`
}

type hotkeysResult struct {
	ConfigPath      string            `json:"config_path"`
	PX1UserConfig   any               `json:"px1_user_config"`
	MCPHotkeys      map[string]string `json:"mcp_hotkeys"`
	PX1Hotkeys      map[string]bool   `json:"px1_hotkeys"`
	HotkeysReady    *bool             `json:"hotkeys_ready"`
	ReadyProfiles   []string          `json:"ready_profiles"`
	MissingHotkeys  []string          `json:"missing_hotkeys"`
	UserConfigError string            `json:"px1_user_config_error,omitempty"`
}

func applyProfile(ctx context.Context, cfg config.Config, configPath string, input applyInput) *mcp.CallToolResult {
	if input.Profile < 0 || input.Profile > 9 {
		return failure(fmt.Errorf("profile must be between 0 and 9"))
	}
	slot := strconv.Itoa(input.Profile)
	hotkeyText, ok := cfg.PrecisionX1.ProfileHotkeys[slot]
	if !ok {
		return failure(fmt.Errorf("profile %d has no hotkey configured in %s", input.Profile, configPath))
	}

	status := px1.GetStatus(cfg, configPath)
	if !status.Running {
		return failure(fmt.Errorf("Precision X1 is not running; open it before applying a profile"))
	}

	var assigned *bool
	if status.PX1UserConfig != nil {
		value := status.PX1Hotkeys[slot]
		assigned = &value
	}
	confirm := input.Confirm != nil && *input.Confirm

	if confirm && assigned != nil && !*assigned {
		if status.PX1UserConfigError != "" {
			return failure(fmt.Errorf(
				"cannot verify Precision X1 profile %d: %s",
				input.Profile, status.PX1UserConfigError,
			))
		}
		return failure(fmt.Errorf(
			"Precision X1 has no hotkey assigned to profile %d. "+
				"Open Precision X1 > Settings > Hotkeys and bind %s to it, then retry.",
			input.Profile, hotkeyText,
		))
	}

	preflight := applyPreflight{
		PX1Running:         status.Running,
		PX1Elevated:        status.PX1Elevated,
		ServerElevated:     status.ServerElevated,
		PX1HotkeyAssigned:  assigned,
		SavedProfiles:      len(status.PX1Profiles),
		PX1UserConfigError: status.PX1UserConfigError,
	}

	if !confirm {
		ready := assigned == nil || *assigned
		warning := "No keys were sent. Re-run with confirm=true after verifying the hotkey in Precision X1."
		if !ready {
			if status.PX1UserConfigError != "" {
				warning = fmt.Sprintf(
					"cannot verify Precision X1 profile %d: %s",
					input.Profile, status.PX1UserConfigError,
				)
			} else {
				warning = fmt.Sprintf(
					"Precision X1 has no hotkey assigned to profile %d. "+
						"Bind %s in Precision X1 > Settings > Hotkeys before using confirm=true.",
					input.Profile, hotkeyText,
				)
			}
		}
		return textResult(dryRunResult{
			Applied:   false,
			DryRun:    true,
			Ready:     ready,
			Profile:   input.Profile,
			Hotkey:    hotkeyText,
			Preflight: preflight,
			Warning:   warning,
		})
	}

	combo, err := hotkey.Parse(hotkeyText)
	if err != nil {
		return failure(err)
	}
	before, err := gpu.ReadSnapshot(ctx)
	if err != nil {
		return failure(err)
	}
	if err := hotkey.Send(combo); err != nil {
		return failure(err)
	}

	time.Sleep(500 * time.Millisecond)
	after, err := gpu.ReadSnapshot(ctx)
	if err != nil {
		return failure(err)
	}
	if gpu.SameLimit(before.PowerLimitW, after.PowerLimitW) {
		time.Sleep(800 * time.Millisecond)
		after, err = gpu.ReadSnapshot(ctx)
		if err != nil {
			return failure(err)
		}
	}

	changed := !gpu.SameLimit(before.PowerLimitW, after.PowerLimitW)
	var applied any
	note := "No power-limit change observed. The profile may only alter the V/F curve, " +
		"which nvidia-smi does not expose; verify clocks/temperature under load."
	if changed {
		applied = true
		note = "Power limit changed, so the profile took effect."
	}

	return textResult(applyResult{
		HotkeySent:        true,
		Applied:           applied,
		PowerLimitChanged: changed,
		Profile:           input.Profile,
		Hotkey:            hotkeyText,
		Sent: sentKeys{
			Modifiers: combo.Modifiers,
			VK:        fmt.Sprintf("0x%x", combo.VK),
		},
		Preflight: preflight,
		GPUBefore: before,
		GPUAfter:  after,
		Note:      note,
	})
}

func profilesPayload(cfg config.Config) profilesResult {
	settings := px1.Read(cfg.PrecisionX1.UserConfigPath)
	result := profilesResult{
		Found:            settings.Found,
		Profiles:         settings.Profiles,
		PX1Hotkeys:       settings.Hotkeys,
		PX1HotkeyDetails: settings.HotkeyDetails,
		MCPHotkeys:       cfg.PrecisionX1.ProfileHotkeys,
		ReadyProfiles:    []string{},
		MissingHotkeys:   []string{},
		UserConfigError:  settings.Error,
	}
	if settings.Path != "" {
		result.UserConfig = settings.Path
	}
	ready, missing := px1.SlotReadiness(settings, px1.CodedSlots(cfg.PrecisionX1.ProfileHotkeys))
	result.ReadyProfiles = ready
	result.MissingHotkeys = missing
	return result
}

func hotkeysPayload(cfg config.Config, configPath string) hotkeysResult {
	status := px1.GetStatus(cfg, configPath)
	result := hotkeysResult{
		ConfigPath:      configPath,
		PX1UserConfig:   status.PX1UserConfig,
		MCPHotkeys:      cfg.PrecisionX1.ProfileHotkeys,
		PX1Hotkeys:      status.PX1Hotkeys,
		HotkeysReady:    status.HotkeysReady,
		ReadyProfiles:   status.ReadyProfiles,
		MissingHotkeys:  status.MissingHotkeys,
		UserConfigError: status.PX1UserConfigError,
	}
	return result
}

func textResult(value any) *mcp.CallToolResult {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return failure(err)
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(data)}}}
}

func failure(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
	}
}
