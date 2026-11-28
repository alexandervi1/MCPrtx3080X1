//go:build windows

package px1

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ProcessInfo is the process-related part of px1_status.
type ProcessInfo struct {
	Installed      bool     `json:"installed"`
	Version        *string  `json:"version"`
	Running        bool     `json:"running"`
	PID            *uint32  `json:"pid"`
	WindowTitle    *string  `json:"window_title"`
	WindowHandle   *uintptr `json:"window_handle"`
	ServerElevated bool     `json:"server_elevated"`
	PX1Path        *string  `json:"px1_path"`
	PX1Elevated    *bool    `json:"px1_elevated"`
}

var (
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	user32   = windows.NewLazySystemDLL("user32.dll")
	versionD = windows.NewLazySystemDLL("version.dll")

	procQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")
	procEnumWindows                = user32.NewProc("EnumWindows")
	procGetWindowThreadProcessID   = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible            = user32.NewProc("IsWindowVisible")
	procGetWindowTextW             = user32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW       = user32.NewProc("GetWindowTextLengthW")
	procGetFileVersionInfoSizeW    = versionD.NewProc("GetFileVersionInfoSizeW")
	procGetFileVersionInfoW        = versionD.NewProc("GetFileVersionInfoW")
	procVerQueryValueW             = versionD.NewProc("VerQueryValueW")
)

// GetProcessInfo inspects Precision X1 and the current process.
func GetProcessInfo(exePath string) ProcessInfo {
	info := ProcessInfo{
		ServerElevated: windows.GetCurrentProcessToken().IsElevated(),
	}
	if _, err := os.Stat(exePath); err == nil {
		info.Installed = true
		if version := fileVersion(exePath); version != "" {
			info.Version = &version
		}
	}

	pid, path, elevated, found := findPX1(processImageName(exePath))
	if !found {
		return info
	}
	info.Running = true
	info.PID = &pid
	info.PX1Elevated = &elevated
	if path != "" {
		info.PX1Path = &path
	}
	title, hwnd := findWindow(pid)
	info.WindowTitle = &title
	info.WindowHandle = &hwnd
	return info
}

func processImageName(exePath string) string {
	name := filepath.Base(exePath)
	if name == "" || name == "." {
		return "PrecisionX_x64.exe"
	}
	return name
}

func findPX1(imageName string) (pid uint32, path string, elevated bool, found bool) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, "", false, false
	}
	defer windows.CloseHandle(snapshot)

	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	if err := windows.Process32First(snapshot, &entry); err != nil {
		return 0, "", false, false
	}
	for {
		if strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), imageName) {
			pid = entry.ProcessID
			break
		}
		if err := windows.Process32Next(snapshot, &entry); err != nil {
			return 0, "", false, false
		}
	}

	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		// Cannot even query the process: report the stricter case.
		return pid, "", errors.Is(err, windows.ERROR_ACCESS_DENIED), true
	}
	defer windows.CloseHandle(handle)

	path, _ = processPath(handle)
	elevated = isHigherIntegrity(handle)
	return pid, path, elevated, true
}

// isHigherIntegrity reports whether the process token's integrity level is
// above the current process. That is the barrier UIPI cares about.
func isHigherIntegrity(process windows.Handle) bool {
	var token windows.Token
	if err := windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token); err != nil {
		return false
	}
	defer token.Close()

	theirs, ok := integrityRID(token)
	if !ok {
		return false
	}
	ours, ok := integrityRID(windows.GetCurrentProcessToken())
	if !ok {
		return false
	}
	return theirs > ours
}

func integrityRID(token windows.Token) (uint32, bool) {
	var size uint32
	_ = windows.GetTokenInformation(token, windows.TokenIntegrityLevel, nil, 0, &size)
	if size == 0 {
		return 0, false
	}
	buffer := make([]byte, size)
	if err := windows.GetTokenInformation(token, windows.TokenIntegrityLevel, &buffer[0], size, &size); err != nil {
		return 0, false
	}
	label := (*windows.SIDAndAttributes)(unsafe.Pointer(&buffer[0]))
	if label.Sid == nil {
		return 0, false
	}
	count := label.Sid.SubAuthorityCount()
	if count == 0 {
		return 0, false
	}
	return label.Sid.SubAuthority(uint32(count - 1)), true
}

func processPath(handle windows.Handle) (string, error) {
	buffer := make([]uint16, windows.MAX_PATH)
	size := uint32(len(buffer))
	result, _, callErr := procQueryFullProcessImageNameW.Call(
		uintptr(handle),
		0,
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if result == 0 {
		return "", callErr
	}
	return windows.UTF16ToString(buffer[:size]), nil
}

type windowSearch struct {
	pid   uint32
	hwnd  uintptr
	title string
}

var (
	windowMu    sync.Mutex
	windowState *windowSearch
)

var enumWindowsCallback = syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
	state := windowState

	var pid uint32
	procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid != state.pid {
		return 1
	}

	visible, _, _ := procIsWindowVisible.Call(hwnd)
	length, _, _ := procGetWindowTextLengthW.Call(hwnd)
	title := ""
	if length > 0 {
		buffer := make([]uint16, length+1)
		procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
		title = windows.UTF16ToString(buffer)
	}

	if state.hwnd == 0 || (visible != 0 && title != "" && state.title == "") {
		state.hwnd = hwnd
		state.title = title
	}
	return 1
})

func findWindow(pid uint32) (string, uintptr) {
	windowMu.Lock()
	defer windowMu.Unlock()
	windowState = &windowSearch{pid: pid}
	procEnumWindows.Call(enumWindowsCallback, 0)
	state := windowState
	windowState = nil
	return state.title, state.hwnd
}

type vsFixedFileInfo struct {
	Signature        uint32
	StrucVersion     uint32
	FileVersionMS    uint32
	FileVersionLS    uint32
	ProductVersionMS uint32
	ProductVersionLS uint32
	FileFlagsMask    uint32
	FileFlags        uint32
	FileOS           uint32
	FileType         uint32
	FileSubtype      uint32
	FileDateMS       uint32
	FileDateLS       uint32
}

func fileVersion(path string) string {
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	var ignore uint32
	size, _, _ := procGetFileVersionInfoSizeW.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		uintptr(unsafe.Pointer(&ignore)),
	)
	if size == 0 {
		return ""
	}

	data := make([]byte, size)
	ok, _, _ := procGetFileVersionInfoW.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		0,
		uintptr(size),
		uintptr(unsafe.Pointer(&data[0])),
	)
	if ok == 0 {
		return ""
	}

	subBlock, _ := windows.UTF16PtrFromString("\\")
	var fixed *vsFixedFileInfo
	var length uint32
	ok, _, _ = procVerQueryValueW.Call(
		uintptr(unsafe.Pointer(&data[0])),
		uintptr(unsafe.Pointer(subBlock)),
		uintptr(unsafe.Pointer(&fixed)),
		uintptr(unsafe.Pointer(&length)),
	)
	if ok == 0 || fixed == nil {
		return ""
	}

	return fmt.Sprintf(
		"%d.%d.%d.%d",
		fixed.FileVersionMS>>16,
		fixed.FileVersionMS&0xffff,
		fixed.FileVersionLS>>16,
		fixed.FileVersionLS&0xffff,
	)
}
