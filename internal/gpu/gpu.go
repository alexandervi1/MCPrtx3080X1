package gpu

import (
	"context"
	"encoding/csv"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Status is the payload of the gpu_status tool.
type Status struct {
	Timestamp string    `json:"timestamp"`
	GPU       GPUStatus `json:"gpu"`
}

type GPUStatus struct {
	Name           any    `json:"name"`
	Driver         string `json:"driver"`
	VBIOS          string `json:"vbios"`
	PState         any    `json:"pstate"`
	Power          Power  `json:"power"`
	Clocks         Clocks `json:"clocks_mhz"`
	TemperatureC   any    `json:"temperature_c"`
	FanPct         any    `json:"fan_pct"`
	UtilizationPct any    `json:"utilization_pct"`
	MemoryMB       Memory `json:"memory_mb"`
}

type Power struct {
	DrawW             any `json:"draw_w"`
	LimitW            any `json:"limit_w"`
	DefaultLimitW     any `json:"default_limit_w"`
	MaxLimitW         any `json:"max_limit_w"`
	LimitPctOfDefault any `json:"limit_pct_of_default"`
}

type Clocks struct {
	Graphics    any `json:"graphics"`
	Memory      any `json:"memory"`
	MaxGraphics any `json:"max_graphics"`
}

type Memory struct {
	Used  any `json:"used"`
	Total any `json:"total"`
}

// Throttle is the payload of the gpu_throttle tool.
type Throttle struct {
	Timestamp     string   `json:"timestamp"`
	ActiveBitmask any      `json:"active_bitmask"`
	Reasons       Reasons  `json:"reasons"`
	Active        []string `json:"active"`
}

type Reasons struct {
	GPUIdle              bool `json:"gpu_idle"`
	SWPowerCap           bool `json:"sw_power_cap"`
	HWSlowdown           bool `json:"hw_slowdown"`
	HWThermalSlowdown    bool `json:"hw_thermal_slowdown"`
	HWPowerBrakeSlowdown bool `json:"hw_power_brake_slowdown"`
	SWThermalSlowdown    bool `json:"sw_thermal_slowdown"`
	SyncBoost            bool `json:"sync_boost"`
}

// Snapshot is the compact before/after payload used to verify a profile change.
type Snapshot struct {
	PowerLimitW       *float64 `json:"power_limit_w"`
	PowerDrawW        any      `json:"power_draw_w"`
	PState            any      `json:"pstate"`
	TemperatureC      any      `json:"temperature_c"`
	ClocksGraphicsMHz any      `json:"clocks_graphics_mhz"`
	FanPct            any      `json:"fan_pct"`
}

var statusFields = []string{
	"name",
	"driver_version",
	"vbios_version",
	"pstate",
	"power.draw",
	"power.limit",
	"power.default_limit",
	"power.max_limit",
	"clocks.current.graphics",
	"clocks.current.memory",
	"clocks.max.graphics",
	"temperature.gpu",
	"fan.speed",
	"utilization.gpu",
	"memory.used",
	"memory.total",
}

var throttleFields = []string{
	"clocks_throttle_reasons.active",
	"clocks_throttle_reasons.gpu_idle",
	"clocks_throttle_reasons.sw_power_cap",
	"clocks_throttle_reasons.hw_slowdown",
	"clocks_throttle_reasons.hw_thermal_slowdown",
	"clocks_throttle_reasons.hw_power_brake_slowdown",
	"clocks_throttle_reasons.sw_thermal_slowdown",
	"clocks_throttle_reasons.sync_boost",
}

// Status reads telemetry for the first GPU.
func ReadStatus(ctx context.Context) (Status, error) {
	rows, err := query(ctx, statusFields)
	if err != nil {
		return Status{}, err
	}
	if len(rows) == 0 {
		return Status{}, fmt.Errorf("nvidia-smi returned no GPU rows")
	}
	row := rows[0]

	limit, limitOK := asFloat(row["power.limit"])
	defaultLimit, defaultOK := asFloat(row["power.default_limit"])
	var limitPct any
	if limitOK && defaultOK && defaultLimit != 0 {
		limitPct = math.Round(limit/defaultLimit*1000) / 10
	}

	return Status{
		Timestamp: now(),
		GPU: GPUStatus{
			Name:   row["name"],
			Driver: asString(row["driver_version"]),
			VBIOS:  asString(row["vbios_version"]),
			PState: row["pstate"],
			Power: Power{
				DrawW:             row["power.draw"],
				LimitW:            numericOrNil(row["power.limit"]),
				DefaultLimitW:     numericOrNil(row["power.default_limit"]),
				MaxLimitW:         numericOrNil(row["power.max_limit"]),
				LimitPctOfDefault: limitPct,
			},
			Clocks: Clocks{
				Graphics:    row["clocks.current.graphics"],
				Memory:      row["clocks.current.memory"],
				MaxGraphics: row["clocks.max.graphics"],
			},
			TemperatureC:   row["temperature.gpu"],
			FanPct:         row["fan.speed"],
			UtilizationPct: row["utilization.gpu"],
			MemoryMB: Memory{
				Used:  row["memory.used"],
				Total: row["memory.total"],
			},
		},
	}, nil
}

// Throttle reads the active NVIDIA clock throttle reasons.
func ReadThrottle(ctx context.Context) (Throttle, error) {
	rows, err := query(ctx, throttleFields)
	if err != nil {
		return Throttle{}, err
	}
	if len(rows) == 0 {
		return Throttle{}, fmt.Errorf("nvidia-smi returned no throttle rows")
	}
	row := rows[0]

	reasons := Reasons{
		GPUIdle:              isActive(row["clocks_throttle_reasons.gpu_idle"]),
		SWPowerCap:           isActive(row["clocks_throttle_reasons.sw_power_cap"]),
		HWSlowdown:           isActive(row["clocks_throttle_reasons.hw_slowdown"]),
		HWThermalSlowdown:    isActive(row["clocks_throttle_reasons.hw_thermal_slowdown"]),
		HWPowerBrakeSlowdown: isActive(row["clocks_throttle_reasons.hw_power_brake_slowdown"]),
		SWThermalSlowdown:    isActive(row["clocks_throttle_reasons.sw_thermal_slowdown"]),
		SyncBoost:            isActive(row["clocks_throttle_reasons.sync_boost"]),
	}

	active := make([]string, 0, 7)
	appendActive := func(name string, value bool) {
		if value {
			active = append(active, name)
		}
	}
	appendActive("gpu_idle", reasons.GPUIdle)
	appendActive("sw_power_cap", reasons.SWPowerCap)
	appendActive("hw_slowdown", reasons.HWSlowdown)
	appendActive("hw_thermal_slowdown", reasons.HWThermalSlowdown)
	appendActive("hw_power_brake_slowdown", reasons.HWPowerBrakeSlowdown)
	appendActive("sw_thermal_slowdown", reasons.SWThermalSlowdown)
	appendActive("sync_boost", reasons.SyncBoost)

	return Throttle{
		Timestamp:     now(),
		ActiveBitmask: row["clocks_throttle_reasons.active"],
		Reasons:       reasons,
		Active:        active,
	}, nil
}

// Snapshot returns the minimal telemetry needed to verify a profile change.
func ReadSnapshot(ctx context.Context) (Snapshot, error) {
	status, err := ReadStatus(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	limit, ok := asFloat(status.GPU.Power.LimitW)
	var limitPtr *float64
	if ok {
		limitPtr = &limit
	}
	return Snapshot{
		PowerLimitW:       limitPtr,
		PowerDrawW:        status.GPU.Power.DrawW,
		PState:            status.GPU.PState,
		TemperatureC:      status.GPU.TemperatureC,
		ClocksGraphicsMHz: status.GPU.Clocks.Graphics,
		FanPct:            status.GPU.FanPct,
	}, nil
}

func query(ctx context.Context, fields []string) ([]map[string]any, error) {
	args := []string{
		"--query-gpu=" + strings.Join(fields, ","),
		"--format=csv,noheader,nounits",
	}
	cmd := exec.CommandContext(ctx, "nvidia-smi", args...)
	out, err := cmd.Output()
	if err != nil {
		details := ""
		if exitErr, ok := err.(*exec.ExitError); ok {
			details = strings.TrimSpace(string(exitErr.Stderr))
		}
		if details == "" {
			details = err.Error()
		}
		return nil, fmt.Errorf("nvidia-smi failed: %s", details)
	}
	return parseCSV(fields, string(out))
}

func parseCSV(fields []string, output string) ([]map[string]any, error) {
	reader := csv.NewReader(strings.NewReader(output))
	reader.TrimLeadingSpace = true
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("parse nvidia-smi output: %w", err)
	}

	rows := make([]map[string]any, 0, len(records))
	for _, record := range records {
		if len(record) == 1 && strings.TrimSpace(record[0]) == "" {
			continue
		}
		row := make(map[string]any, len(fields))
		for i, field := range fields {
			if i < len(record) {
				row[field] = normalize(record[i])
			} else {
				row[field] = nil
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func normalize(value string) any {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(trimmed, "0x") || strings.HasPrefix(trimmed, "0X") {
		if number, err := strconv.ParseUint(trimmed[2:], 16, 64); err == nil {
			return float64(number)
		}
	}
	if strings.EqualFold(trimmed, "n/a") || strings.EqualFold(trimmed, "[n/a]") {
		return trimmed
	}
	number, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return trimmed
	}
	return number
}

// numericOrNil keeps a numeric value and turns anything else into null, which
// matches the Node 0.2 contract for power limits.
func numericOrNil(value any) any {
	if number, ok := asFloat(value); ok {
		return number
	}
	return nil
}

func asString(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func asFloat(value any) (float64, bool) {
	if value == nil {
		return 0, false
	}
	switch typed := value.(type) {
	case float64:
		return typed, true
	case int:
		return float64(typed), true
	case string:
		number, err := strconv.ParseFloat(typed, 64)
		if err != nil {
			return 0, false
		}
		return number, true
	default:
		return 0, false
	}
}

func isActive(value any) bool {
	if value == nil {
		return false
	}
	text := strings.ToLower(strings.TrimSpace(fmt.Sprint(value)))
	if text == "" || text == "0" || text == "not active" || text == "false" ||
		text == "n/a" || text == "[n/a]" {
		return false
	}
	if strings.HasPrefix(text, "0x") && strings.Trim(text[2:], "0") == "" {
		return false
	}
	return true
}

// SameLimit reports whether two optional power limits are equal. Two nil values
// are equal; nil and a number are not.
func SameLimit(a, b *float64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func now() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
}
