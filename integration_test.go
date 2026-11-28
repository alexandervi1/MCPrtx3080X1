//go:build windows && integration

package main_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/sys/windows"

	"github.com/alexandervi1/MCPrtx3080X1/internal/hotkey"
)

func TestLiveServer(t *testing.T) {
	exe := os.Getenv("PX1_MCP_EXE")
	if exe == "" {
		exe = "./px1-mcp.exe"
	}
	exe, err := filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(exe); err != nil {
		t.Fatalf("server binary not found at %s (run go build -o px1-mcp.exe .): %v", exe, err)
	}

	configPath := os.Getenv("PX1_MCP_CONFIG")
	if configPath == "" {
		configPath, err = filepath.Abs("px1-mcp.config.json")
		if err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	client := mcp.NewClient(&mcp.Implementation{Name: "px1-mcp-test", Version: "1.0.0"}, nil)
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), "PX1_MCP_CONFIG="+configPath)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer session.Close()

	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("tools/list: %v", err)
	}
	names := make([]string, 0, len(tools.Tools))
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
		if tool.Name == "px1_apply_profile" {
			schema, ok := tool.InputSchema.(map[string]any)
			if !ok {
				t.Fatalf("apply input schema = %T, want map", tool.InputSchema)
			}
			required, _ := schema["required"].([]any)
			if len(required) != 1 || required[0] != "profile" {
				t.Fatalf("apply required = %v, want [profile]", required)
			}
			properties, _ := schema["properties"].(map[string]any)
			if _, ok := properties["confirm"]; !ok {
				t.Fatalf("apply schema has no confirm property: %#v", schema)
			}
		}
	}
	t.Logf("tools: %v", names)
	if len(tools.Tools) != 6 {
		t.Fatalf("tools = %d, want 6: %v", len(tools.Tools), names)
	}

	var status struct {
		Installed bool            `json:"installed"`
		Running   bool            `json:"running"`
		Elevated  bool            `json:"server_elevated"`
		PX1Elev   *bool           `json:"px1_elevated"`
		Profiles  []any           `json:"px1_profiles"`
		Hotkeys   map[string]bool `json:"px1_hotkeys"`
		Ready     []string        `json:"ready_profiles"`
	}
	status = decode[struct {
		Installed bool            `json:"installed"`
		Running   bool            `json:"running"`
		Elevated  bool            `json:"server_elevated"`
		PX1Elev   *bool           `json:"px1_elevated"`
		Profiles  []any           `json:"px1_profiles"`
		Hotkeys   map[string]bool `json:"px1_hotkeys"`
		Ready     []string        `json:"ready_profiles"`
	}](t, call(t, ctx, session, "px1_status", nil))
	t.Logf("px1_status: installed=%v running=%v server_elevated=%v px1_elevated=%s profiles=%d ready=%v",
		status.Installed, status.Running, status.Elevated, ptrBool(status.PX1Elev), len(status.Profiles), status.Ready)
	if !status.Installed {
		t.Skip("Precision X1 is not installed on this machine")
	}

	var gpu struct {
		GPU struct {
			Name  string `json:"name"`
			Power struct {
				LimitW *float64 `json:"limit_w"`
			} `json:"power"`
		} `json:"gpu"`
	}
	gpu = decode[struct {
		GPU struct {
			Name  string `json:"name"`
			Power struct {
				LimitW *float64 `json:"limit_w"`
			} `json:"power"`
		} `json:"gpu"`
	}](t, call(t, ctx, session, "gpu_status", nil))
	if gpu.GPU.Power.LimitW == nil {
		t.Fatalf("gpu_status returned no power limit: %#v", gpu)
	}
	t.Logf("gpu: %s limit=%.1fW", gpu.GPU.Name, *gpu.GPU.Power.LimitW)

	throttle := decode[struct {
		ActiveBitmask any      `json:"active_bitmask"`
		Active        []string `json:"active"`
	}](t, call(t, ctx, session, "gpu_throttle", nil))
	if _, ok := throttle.ActiveBitmask.(float64); !ok {
		t.Fatalf("active_bitmask = %#v (%T), want a JSON number", throttle.ActiveBitmask, throttle.ActiveBitmask)
	}
	t.Logf("throttle: bitmask=%v active=%v", throttle.ActiveBitmask, throttle.Active)

	profiles := decode[struct {
		Found    bool              `json:"found"`
		Profiles []json.RawMessage `json:"profiles"`
		MCPKeys  map[string]string `json:"mcp_hotkeys"`
		PX1Keys  map[string]bool   `json:"px1_hotkeys"`
		Ready    []string          `json:"ready_profiles"`
		Missing  []string          `json:"missing_hotkeys"`
	}](t, call(t, ctx, session, "px1_profiles", nil))
	if !profiles.Found {
		t.Fatalf("px1_profiles did not find user.config")
	}
	if len(profiles.MCPKeys) != 10 || len(profiles.PX1Keys) != 10 {
		t.Fatalf("hotkey maps: mcp=%d px1=%d, want 10/10", len(profiles.MCPKeys), len(profiles.PX1Keys))
	}
	t.Logf("profiles=%d ready=%v missing=%v", len(profiles.Profiles), profiles.Ready, profiles.Missing)

	hotkeys := decode[struct {
		Ready  *bool           `json:"hotkeys_ready"`
		PX1    map[string]bool `json:"px1_hotkeys"`
		Config string          `json:"config_path"`
	}](t, call(t, ctx, session, "px1_hotkeys", nil))
	if hotkeys.Config != configPath {
		t.Fatalf("config_path = %q, want %q", hotkeys.Config, configPath)
	}
	t.Logf("hotkeys_ready=%s assigned=%v", ptrBool(hotkeys.Ready), hotkeys.PX1)

	dryRun := decode[struct {
		DryRun    bool           `json:"dry_run"`
		Ready     bool           `json:"ready"`
		Profile   int            `json:"profile"`
		Hotkey    string         `json:"hotkey"`
		Preflight map[string]any `json:"preflight"`
		Warning   string         `json:"warning"`
	}](t, call(t, ctx, session, "px1_apply_profile", map[string]any{"profile": 1, "confirm": false}))
	if !dryRun.DryRun || dryRun.Profile != 1 || dryRun.Hotkey != "ctrl+alt+1" {
		t.Fatalf("unexpected dry-run: %#v", dryRun)
	}
	t.Logf("dry-run: ready=%v assigned=%v warning=%q", dryRun.Ready, dryRun.Preflight["px1_hotkey_assigned"], dryRun.Warning)

	badProfile := call(t, ctx, session, "px1_apply_profile", map[string]any{"profile": 12})
	if !badProfile.IsError {
		t.Fatalf("profile 12 should be rejected, got %s", textOf(badProfile))
	}

	confirmed := call(t, ctx, session, "px1_apply_profile", map[string]any{"profile": 1, "confirm": true})
	if !confirmed.IsError {
		t.Fatalf("confirm without an assigned hotkey should be rejected, got %s", textOf(confirmed))
	}
	t.Logf("confirm guard: %s", textOf(confirmed))
}

func TestMissingUserConfig(t *testing.T) {
	exe, err := filepath.Abs("./px1-mcp.exe")
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(t.TempDir(), "px1-mcp.config.json")
	config := `{"precisionX1":{"userConfigPath":"C:\\definitely\\not\\present\\user.config","profileHotkeys":{"0":"ctrl+alt+0","1":"ctrl+alt+1"}}}`
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "px1-mcp-test", Version: "1.0.0"}, nil)
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), "PX1_MCP_CONFIG="+configPath)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer session.Close()

	profiles := decode[struct {
		Found   bool     `json:"found"`
		Ready   []string `json:"ready_profiles"`
		Missing []string `json:"missing_hotkeys"`
		Error   string   `json:"px1_user_config_error"`
	}](t, call(t, ctx, session, "px1_profiles", nil))
	if profiles.Found {
		t.Fatal("missing user.config reported as found")
	}
	if len(profiles.Ready) != 0 || len(profiles.Missing) != 0 {
		t.Fatalf("missing user.config should yield empty readiness, got ready=%v missing=%v",
			profiles.Ready, profiles.Missing)
	}
	if profiles.Error == "" {
		t.Fatal("missing user.config should be reported in px1_user_config_error")
	}

	status := decode[struct {
		Missing      []string `json:"missing_hotkeys"`
		HotkeysReady *bool    `json:"hotkeys_ready"`
		Error        string   `json:"px1_user_config_error"`
	}](t, call(t, ctx, session, "px1_status", nil))
	if len(status.Missing) != 0 {
		t.Fatalf("status missing_hotkeys = %v, want empty when user.config is absent", status.Missing)
	}
	if status.HotkeysReady != nil {
		t.Fatalf("hotkeys_ready = %v, want null when user.config is absent", ptrBool(status.HotkeysReady))
	}
	if status.Error == "" {
		t.Fatal("status should expose px1_user_config_error")
	}
	t.Logf("missing config: %s", status.Error)

	dryRun := decode[struct {
		Ready     bool   `json:"ready"`
		Warning   string `json:"warning"`
		Preflight struct {
			Assigned *bool  `json:"px1_hotkey_assigned"`
			Error    string `json:"px1_user_config_error"`
		} `json:"preflight"`
	}](t, call(t, ctx, session, "px1_apply_profile", map[string]any{"profile": 0, "confirm": false}))
	if dryRun.Ready {
		t.Fatal("unreadable user.config must not be reported as ready")
	}
	if dryRun.Preflight.Error == "" {
		t.Fatal("apply preflight should expose px1_user_config_error")
	}
	if dryRun.Preflight.Assigned == nil || *dryRun.Preflight.Assigned {
		t.Fatalf("px1_hotkey_assigned = %v, want false", ptrBool(dryRun.Preflight.Assigned))
	}
	if !strings.Contains(dryRun.Warning, "cannot verify") {
		t.Fatalf("warning = %q, want cannot verify", dryRun.Warning)
	}

	confirmed := call(t, ctx, session, "px1_apply_profile", map[string]any{"profile": 0, "confirm": true})
	if !confirmed.IsError {
		t.Fatalf("confirm with unreadable user.config should fail, got %s", textOf(confirmed))
	}
	if !strings.Contains(textOf(confirmed), "cannot verify") {
		t.Fatalf("confirm error = %q, want cannot verify", textOf(confirmed))
	}
}

func TestAutoDiscoveryMiss(t *testing.T) {
	exe, err := filepath.Abs("./px1-mcp.exe")
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(t.TempDir(), "px1-mcp.config.json")
	config := `{"precisionX1":{"userConfigPath":"","profileHotkeys":{"0":"ctrl+alt+0"}}}`
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "px1-mcp-test", Version: "1.0.0"}, nil)
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(),
		"PX1_MCP_CONFIG="+configPath,
		"LOCALAPPDATA="+t.TempDir(),
	)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer session.Close()

	profiles := decode[struct {
		Found   bool     `json:"found"`
		Ready   []string `json:"ready_profiles"`
		Missing []string `json:"missing_hotkeys"`
		Error   string   `json:"px1_user_config_error"`
	}](t, call(t, ctx, session, "px1_profiles", nil))
	if profiles.Found {
		t.Fatal("empty LOCALAPPDATA should not find user.config")
	}
	if len(profiles.Ready) != 0 || len(profiles.Missing) != 0 {
		t.Fatalf("readiness should be empty, got ready=%v missing=%v", profiles.Ready, profiles.Missing)
	}
	if profiles.Error != "" {
		t.Fatalf("auto-discovery miss should not set px1_user_config_error, got %q", profiles.Error)
	}

	dryRun := decode[struct {
		Ready     bool `json:"ready"`
		Preflight struct {
			Assigned *bool  `json:"px1_hotkey_assigned"`
			Error    string `json:"px1_user_config_error"`
		} `json:"preflight"`
	}](t, call(t, ctx, session, "px1_apply_profile", map[string]any{"profile": 0, "confirm": false}))
	if !dryRun.Ready {
		t.Fatal("auto-discovery miss should leave ready=true (unverifiable, parity with 0.2)")
	}
	if dryRun.Preflight.Assigned != nil {
		t.Fatalf("px1_hotkey_assigned = %v, want null", ptrBool(dryRun.Preflight.Assigned))
	}
	if dryRun.Preflight.Error != "" {
		t.Fatalf("preflight error = %q, want empty", dryRun.Preflight.Error)
	}
}

func TestSendInputReachesHotkey(t *testing.T) {
	const (
		modAlt     = 0x0001
		modControl = 0x0002
		vkF12      = 0x7B
		wmHotkey   = 0x0312
	)

	user32 := windows.NewLazySystemDLL("user32.dll")
	registerHotKey := user32.NewProc("RegisterHotKey")
	unregisterHotKey := user32.NewProc("UnregisterHotKey")
	getMessage := user32.NewProc("GetMessageW")

	type msg struct {
		Hwnd    uintptr
		Message uint32
		_       uint32
		WParam  uintptr
		LParam  uintptr
		Time    uint32
		X       int32
		Y       int32
	}

	ready := make(chan error, 1)
	received := make(chan struct{}, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		ok, _, callErr := registerHotKey.Call(0, 1, modControl|modAlt, vkF12)
		if ok == 0 {
			ready <- fmt.Errorf("RegisterHotKey: %v", callErr)
			return
		}
		defer unregisterHotKey.Call(0, 1)
		ready <- nil

		var message msg
		for {
			result, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
			if int32(result) == -1 {
				return
			}
			if message.Message == wmHotkey {
				received <- struct{}{}
				return
			}
		}
	}()

	if err := <-ready; err != nil {
		t.Skipf("global hotkey listener unavailable: %v", err)
	}
	combo, err := hotkey.Parse("ctrl+alt+F12")
	if err != nil {
		t.Fatal(err)
	}
	if err := hotkey.Send(combo); err != nil {
		t.Fatalf("send: %v", err)
	}

	select {
	case <-received:
	case <-time.After(3 * time.Second):
		t.Fatal("SendInput did not trigger the registered hotkey")
	}
}

func TestSendInputReachesLowLevelHook(t *testing.T) {
	const (
		whKeyboardLL = 13
		wmKeyDown    = 0x0100
		wmKeyUp      = 0x0101
		wmSysKeyDown = 0x0104
		wmSysKeyUp   = 0x0105
		wmQuit       = 0x0012
	)

	user32 := windows.NewLazySystemDLL("user32.dll")
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")
	setWindowsHookEx := user32.NewProc("SetWindowsHookExW")
	callNextHookEx := user32.NewProc("CallNextHookEx")
	unhookWindowsHookEx := user32.NewProc("UnhookWindowsHookEx")
	getMessage := user32.NewProc("GetMessageW")
	postThreadMessage := user32.NewProc("PostThreadMessageW")
	getCurrentThreadID := kernel32.NewProc("GetCurrentThreadId")
	getModuleHandle := kernel32.NewProc("GetModuleHandleW")

	type keyboardEvent struct {
		vk uint16
		up bool
	}
	events := make(chan keyboardEvent, 16)
	ready := make(chan error, 1)
	threadIDCh := make(chan uint32, 1)
	done := make(chan struct{})

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		threadID, _, _ := getCurrentThreadID.Call()
		threadIDCh <- uint32(threadID)
		module, _, _ := getModuleHandle.Call(0)

		var hook uintptr
		callback := syscall.NewCallback(func(nCode, wParam, lParam uintptr) uintptr {
			if int32(nCode) >= 0 {
				type kbdllHookStruct struct {
					VkCode    uint32
					ScanCode  uint32
					Flags     uint32
					Time      uint32
					ExtraInfo uintptr
				}
				info := (*kbdllHookStruct)(unsafe.Pointer(lParam))
				vk := uint16(info.VkCode)
				switch vk {
				case 0xA2, 0xA3: // left/right control
					vk = 0x11
				case 0xA4, 0xA5: // left/right alt
					vk = 0x12
				case 0xA0, 0xA1: // left/right shift
					vk = 0x10
				}
				switch uint32(wParam) {
				case wmKeyDown, wmSysKeyDown:
					events <- keyboardEvent{vk: vk}
				case wmKeyUp, wmSysKeyUp:
					events <- keyboardEvent{vk: vk, up: true}
				}
			}
			result, _, _ := callNextHookEx.Call(hook, nCode, wParam, lParam)
			return result
		})

		installed, _, callErr := setWindowsHookEx.Call(whKeyboardLL, callback, module, 0)
		if installed == 0 {
			ready <- fmt.Errorf("SetWindowsHookEx: %v", callErr)
			return
		}
		hook = installed
		ready <- nil

		var message struct {
			Hwnd    uintptr
			Message uint32
			_       uint32
			WParam  uintptr
			LParam  uintptr
			Time    uint32
			X       int32
			Y       int32
		}
		for {
			result, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
			if int32(result) == -1 || message.Message == wmQuit {
				break
			}
		}
		unhookWindowsHookEx.Call(hook)
		close(done)
	}()

	if err := <-ready; err != nil {
		t.Skipf("low-level keyboard hook unavailable: %v", err)
	}
	threadID := <-threadIDCh

	combo, err := hotkey.Parse("ctrl+alt+F12")
	if err != nil {
		t.Fatal(err)
	}
	if err := hotkey.Send(combo); err != nil {
		t.Fatalf("send: %v", err)
	}

	want := []keyboardEvent{
		{vk: 0x11}, {vk: 0x12}, {vk: 0x7B},
		{vk: 0x7B, up: true}, {vk: 0x12, up: true}, {vk: 0x11, up: true},
	}
	got := make([]keyboardEvent, 0, len(want))
	timeout := time.After(3 * time.Second)
	for len(got) < len(want) {
		select {
		case event := <-events:
			got = append(got, event)
		case <-timeout:
			postThreadMessage.Call(uintptr(threadID), wmQuit, 0, 0)
			<-done
			t.Fatalf("hook events = %v, want %v", got, want)
		}
	}
	postThreadMessage.Call(uintptr(threadID), wmQuit, 0, 0)
	<-done

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("hook events = %v, want %v", got, want)
		}
	}
}

func call(t *testing.T, ctx context.Context, session *mcp.ClientSession, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return result
}

func decode[T any](t *testing.T, result *mcp.CallToolResult) T {
	t.Helper()
	if result.IsError {
		t.Fatalf("tool error: %s", textOf(result))
	}
	var value T
	if err := json.Unmarshal([]byte(textOf(result)), &value); err != nil {
		t.Fatalf("decode: %v\n%s", err, textOf(result))
	}
	return value
}

func ptrBool(value *bool) string {
	if value == nil {
		return "null"
	}
	return fmt.Sprintf("%v", *value)
}

func textOf(result *mcp.CallToolResult) string {
	var builder strings.Builder
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			builder.WriteString(text.Text)
		}
	}
	return builder.String()
}
