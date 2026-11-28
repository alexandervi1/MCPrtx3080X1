package hotkey

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		modifiers []uint16
		vk        uint16
	}{
		{"ctrl alt 1", "ctrl+alt+1", []uint16{VKControl, VKMenu}, 0x31},
		{"uppercase", "CTRL+ALT+0", []uint16{VKControl, VKMenu}, 0x30},
		{"control alias", "control+shift+9", []uint16{VKControl, VKShift}, 0x39},
		{"function key", "ctrl+alt+F12", []uint16{VKControl, VKMenu}, 0x7b},
		{"f1", "shift+f1", []uint16{VKShift}, 0x70},
		{"numpad0", "ctrl+alt+numpad0", []uint16{VKControl, VKMenu}, 0x60},
		{"numpad9", "ctrl+alt+numpad9", []uint16{VKControl, VKMenu}, 0x69},
		{"num5", "shift+num5", []uint16{VKShift}, 0x65},
		{"duplicate modifier", "ctrl+control+alt+2", []uint16{VKControl, VKMenu}, 0x32},
		{"spaces around parts", " ctrl + alt + 3 ", []uint16{VKControl, VKMenu}, 0x33},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			combo, err := Parse(tt.input)
			if err != nil {
				t.Fatalf("Parse(%q) returned error: %v", tt.input, err)
			}
			if combo.VK != tt.vk {
				t.Fatalf("Parse(%q).VK = 0x%x, want 0x%x", tt.input, combo.VK, tt.vk)
			}
			if len(combo.Modifiers) != len(tt.modifiers) {
				t.Fatalf("Parse(%q).Modifiers = %v, want %v", tt.input, combo.Modifiers, tt.modifiers)
			}
			for i := range combo.Modifiers {
				if combo.Modifiers[i] != tt.modifiers[i] {
					t.Fatalf("Parse(%q).Modifiers = %v, want %v", tt.input, combo.Modifiers, tt.modifiers)
				}
			}
		})
	}
}

func TestParseRejects(t *testing.T) {
	for _, input := range []string{
		"",
		"1",
		"ctrl",
		"ctrl+alt",
		"ctrl+alt+x",
		"ctrl+alt+10",
		"ctrl+alt+f13",
		"ctrl+alt+numpad10",
		"ctrl+alt+numpad",
		"ctrl+alt+1+2",
		"ctrl+alt+pageup",
	} {
		t.Run(input, func(t *testing.T) {
			if _, err := Parse(input); err == nil {
				t.Fatalf("Parse(%q) succeeded, want error", input)
			}
		})
	}
}
