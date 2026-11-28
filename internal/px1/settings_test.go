package px1

import (
	"strings"
	"testing"
)

const fixture = `<?xml version="1.0" encoding="utf-8"?>
<configuration>
  <userSettings>
    <PX18.Properties.Settings>
      <setting name="General_StartMinimized" serializeAs="String"><value>True</value></setting>
      <setting name="Profile_Hotkey0" serializeAs="Xml"><value></value></setting>
      <setting name="Profile_Hotkey1" serializeAs="Xml"><value><Hotkey><nVirtKey>49</nVirtKey></Hotkey></value></setting>
      <setting name="Profile_Hotkey2" serializeAs="Xml"><value>   </value></setting>
      <setting name="VgaProfiles" serializeAs="Xml"><value>
        <VgaProfiles><Items>
          <GpuProfiles>
            <index>0</index>
            <Items><GpuProfile>
              <GpuClockOffset>15</GpuClockOffset>
              <MemoryClockOffset>200</MemoryClockOffset>
              <GpuVoltageControlPercent>0</GpuVoltageControlPercent>
              <PowerTarget>70.316</PowerTarget>
              <GpuTempTarget>75.74609</GpuTempTarget>
              <GpuFan0SpeedAuto>false</GpuFan0SpeedAuto>
              <GpuFan0Speed>42</GpuFan0Speed>
            </GpuProfile></Items>
          </GpuProfiles>
          <GpuProfiles>
            <index>4294967295</index>
            <Items><GpuProfile>
              <PowerTarget>100</PowerTarget>
              <GpuTempTarget>83</GpuTempTarget>
              <GpuFan0SpeedAuto>true</GpuFan0SpeedAuto>
            </GpuProfile></Items>
          </GpuProfiles>
        </Items></VgaProfiles>
      </value></setting>
    </PX18.Properties.Settings>
  </userSettings>
</configuration>`

func TestParseUserConfig(t *testing.T) {
	hotkeys, details, profiles, err := ParseUserConfig([]byte(fixture))
	if err != nil {
		t.Fatalf("ParseUserConfig returned error: %v", err)
	}

	if len(hotkeys) != 10 {
		t.Fatalf("hotkeys has %d slots, want 10", len(hotkeys))
	}
	if hotkeys["0"] {
		t.Fatal("slot 0 should be unassigned")
	}
	if !hotkeys["1"] {
		t.Fatal("slot 1 should be assigned")
	}
	if hotkeys["2"] {
		t.Fatal("whitespace-only hotkey should be unassigned")
	}
	if !strings.Contains(details["1"], "nVirtKey") {
		t.Fatalf("slot 1 detail = %q, want raw XML", details["1"])
	}
	if details["0"] != "" {
		t.Fatalf("slot 0 detail = %q, want empty", details["0"])
	}

	if len(profiles) != 2 {
		t.Fatalf("profiles = %d, want 2", len(profiles))
	}
	first := profiles[0]
	if first.Index != 0 {
		t.Fatalf("first index = %d, want 0", first.Index)
	}
	if first.PowerTargetPct != 70.316 {
		t.Fatalf("first power = %v, want 70.316", first.PowerTargetPct)
	}
	if first.TempTargetC != 75.74609 {
		t.Fatalf("first temp = %v, want 75.74609", first.TempTargetC)
	}
	if first.ClockOffsetMHz != 15 || first.MemoryOffsetMHz != 200 {
		t.Fatalf("first offsets = %v/%v, want 15/200", first.ClockOffsetMHz, first.MemoryOffsetMHz)
	}
	if first.Fan0Auto || first.Fan0SpeedPct != 42 {
		t.Fatalf("first fan = %v/%v, want manual/42", first.Fan0Auto, first.Fan0SpeedPct)
	}
	if profiles[1].Index != -1 {
		t.Fatalf("default index = %d, want -1", profiles[1].Index)
	}
	if !profiles[1].Fan0Auto {
		t.Fatal("default profile fan0_auto should be true")
	}
}

func TestParseUserConfigMalformed(t *testing.T) {
	if _, _, _, err := ParseUserConfig([]byte("<configuration><oops>")); err == nil {
		t.Fatal("malformed XML should return an error")
	}
}

func TestReadMissingFile(t *testing.T) {
	settings := Read("C:\\definitely\\not\\present\\user.config")
	if settings.Found {
		t.Fatal("missing file should not be found")
	}
	if len(settings.Hotkeys) != 10 || len(settings.HotkeyDetails) != 10 {
		t.Fatal("missing file should still expose ten empty slots")
	}
	if len(settings.Profiles) != 0 {
		t.Fatal("missing file should have no profiles")
	}
}
