//go:build windows

package hotkey

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	inputKeyboard  = 1
	keyeventfKeyUp = 0x0002
)

type keyboardInput struct {
	WVk         uint16
	WScan       uint16
	DwFlags     uint32
	Time        uint32
	DwExtraInfo uintptr
}

// input mirrors the Win64 INPUT struct (40 bytes, union padded to 32).
type input struct {
	Type uint32
	_    uint32
	Ki   keyboardInput
	_    [8]byte
}

var (
	user32DLL     = windows.NewLazySystemDLL("user32.dll")
	procSendInput = user32DLL.NewProc("SendInput")
)

// Send injects the combination with SendInput. The whole sequence is one
// atomic batch: modifiers down, key down, key up, modifiers up.
func Send(combo Combo) error {
	events := make([]input, 0, len(combo.Modifiers)*2+2)
	for _, modifier := range combo.Modifiers {
		events = append(events, keyEvent(modifier, 0))
	}
	events = append(events, keyEvent(combo.VK, 0))
	events = append(events, keyEvent(combo.VK, keyeventfKeyUp))
	for i := len(combo.Modifiers) - 1; i >= 0; i-- {
		events = append(events, keyEvent(combo.Modifiers[i], keyeventfKeyUp))
	}

	inserted, _, callErr := procSendInput.Call(
		uintptr(len(events)),
		uintptr(unsafe.Pointer(&events[0])),
		unsafe.Sizeof(events[0]),
	)
	if int(inserted) != len(events) {
		return fmt.Errorf(
			"SendInput inserted %d of %d events (blocked by UIPI or another hook?): %v",
			inserted, len(events), callErr,
		)
	}
	return nil
}

func keyEvent(vk uint16, flags uint32) input {
	return input{Type: inputKeyboard, Ki: keyboardInput{WVk: vk, DwFlags: flags}}
}
