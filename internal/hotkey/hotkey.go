package hotkey

import (
	"fmt"
	"strings"
)

// Virtual-key codes used by the profiles. They match the Win32 VK_* values.
const (
	VKShift   uint16 = 0x10
	VKControl uint16 = 0x11
	VKMenu    uint16 = 0x12 // Alt
)

var modifierVK = map[string]uint16{
	"ctrl":    VKControl,
	"control": VKControl,
	"alt":     VKMenu,
	"shift":   VKShift,
}

// Combo is a validated key combination ready to be sent.
type Combo struct {
	Modifiers []uint16
	VK        uint16
}

// Parse accepts "<modifier>+...+<key>" where modifier is ctrl, control, alt or
// shift and key is 0-9 or F1-F12. Anything else is rejected.
func Parse(hotkey string) (Combo, error) {
	parts := strings.Split(strings.ToLower(hotkey), "+")
	modifiers := make([]uint16, 0, 3)
	seen := make(map[uint16]bool, 3)
	var key string

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if vk, ok := modifierVK[part]; ok {
			if !seen[vk] {
				seen[vk] = true
				modifiers = append(modifiers, vk)
			}
			continue
		}
		if key != "" {
			return Combo{}, fmt.Errorf("invalid hotkey: %s", hotkey)
		}
		key = part
	}

	if key == "" {
		return Combo{}, fmt.Errorf("invalid hotkey: %s", hotkey)
	}
	if len(modifiers) == 0 {
		return Combo{}, fmt.Errorf("hotkey must include a modifier: %s", hotkey)
	}

	vk, ok := keyVK(key)
	if !ok {
		return Combo{}, fmt.Errorf("unsupported hotkey key: %s (use 0-9, numpad0-9 or F1-F12)", key)
	}

	return Combo{Modifiers: modifiers, VK: vk}, nil
}

func keyVK(key string) (uint16, bool) {
	if len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
		return uint16(0x30) + uint16(key[0]-'0'), true
	}
	if len(key) >= 7 && strings.HasPrefix(key, "numpad") {
		var n int
		if _, err := fmt.Sscanf(key[6:], "%d", &n); err == nil && n >= 0 && n <= 9 && fmt.Sprintf("numpad%d", n) == key {
			return uint16(0x60 + n), true
		}
	}
	if len(key) >= 4 && strings.HasPrefix(key, "num") {
		var n int
		if _, err := fmt.Sscanf(key[3:], "%d", &n); err == nil && n >= 0 && n <= 9 && fmt.Sprintf("num%d", n) == key {
			return uint16(0x60 + n), true
		}
	}
	if len(key) >= 2 && key[0] == 'f' {
		var n int
		if _, err := fmt.Sscanf(key[1:], "%d", &n); err == nil && n >= 1 && n <= 12 && fmt.Sprintf("f%d", n) == key {
			return uint16(0x6f + n), true
		}
	}
	return 0, false
}
