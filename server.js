import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import { z } from "zod";
import { execFile } from "node:child_process";
import { existsSync, readFileSync, readdirSync, statSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const CONFIG_PATH = process.env.PX1_MCP_CONFIG || path.join(__dirname, "px1-mcp.config.json");

const DEFAULT_CONFIG = {
  precisionX1: {
    installDir: "C:\\Program Files\\EVGA\\Precision X1",
    exe: "C:\\Program Files\\EVGA\\Precision X1\\PrecisionX_x64.exe",
    userConfigPath: null,
    profileHotkeys: {
      "0": "ctrl+alt+0",
      "1": "ctrl+alt+1",
      "2": "ctrl+alt+2",
      "3": "ctrl+alt+3",
      "4": "ctrl+alt+4",
      "5": "ctrl+alt+5",
      "6": "ctrl+alt+6",
      "7": "ctrl+alt+7",
      "8": "ctrl+alt+8",
      "9": "ctrl+alt+9"
    }
  }
};

function loadConfig() {
  if (!existsSync(CONFIG_PATH)) return DEFAULT_CONFIG;
  try {
    const parsed = JSON.parse(readFileSync(CONFIG_PATH, "utf8"));
    return {
      ...DEFAULT_CONFIG,
      ...parsed,
      precisionX1: { ...DEFAULT_CONFIG.precisionX1, ...(parsed.precisionX1 || {}) }
    };
  } catch (error) {
    console.error(`px1-mcp: invalid config ${CONFIG_PATH}: ${error.message}`);
    return DEFAULT_CONFIG;
  }
}

function findPx1UserConfig() {
  const configured = loadConfig().precisionX1.userConfigPath;
  if (configured) return configured;
  const localAppData = process.env.LOCALAPPDATA;
  if (!localAppData) return null;

  const base = path.join(localAppData, "EVGA_Co.,_Ltd");
  if (!existsSync(base)) return null;

  const candidates = [];
  try {
    for (const entry of readdirSync(base)) {
      if (!entry.startsWith("PrecisionX_x64.exe_Url_")) continue;
      const appPath = path.join(base, entry);
      for (const version of readdirSync(appPath)) {
        const candidate = path.join(appPath, version, "user.config");
        if (existsSync(candidate)) candidates.push(candidate);
      }
    }
  } catch {
    return null;
  }

  if (candidates.length === 0) return null;
  return candidates.sort((a, b) => statSync(b).mtimeMs - statSync(a).mtimeMs)[0];
}

async function readPx1Settings() {
  const userConfigPath = findPx1UserConfig();
  if (!userConfigPath) {
    return { found: false, path: null, hotkeys: {}, hotkey_details: {}, profiles: [] };
  }

  const escaped = userConfigPath.replace(/'/g, "''");
  const script = [
    "$ErrorActionPreference = 'Stop'",
    `$path = '${escaped}'`,
    "if (-not (Test-Path -LiteralPath $path)) {",
    "  [pscustomobject]@{ found = $false; path = $path; hotkeys = @{}; hotkey_details = @{}; profiles = @() } | ConvertTo-Json -Depth 6 -Compress",
    "  exit 0",
    "}",
    "[xml]$doc = Get-Content -LiteralPath $path -Raw",
    "$settings = $doc.configuration.userSettings.'PX18.Properties.Settings'.setting",
    "$hotkeys = [ordered]@{}",
    "$details = [ordered]@{}",
    "foreach ($i in 0..9) {",
    "  $node = $settings | Where-Object { $_.name -eq ('Profile_Hotkey' + $i) } | Select-Object -First 1",
    "  $raw = if ($node -and $node.value) { $node.value.InnerXml.Trim() } else { '' }",
    "  $hotkeys[\"$i\"] = [bool]$raw",
    "  $details[\"$i\"] = $raw",
    "}",
    "$profiles = @()",
    "foreach ($group in $doc.SelectNodes('//GpuProfiles')) {",
    "  $gp = $group.SelectSingleNode('./Items/GpuProfile')",
    "  if (-not $gp) { continue }",
    "  $profiles += [pscustomobject]@{",
    "    index = [int64]$group.index",
    "    power_target_pct = [double]::Parse([string]$gp.PowerTarget, [Globalization.CultureInfo]::InvariantCulture)",
    "    temp_target_c = [double]::Parse([string]$gp.GpuTempTarget, [Globalization.CultureInfo]::InvariantCulture)",
    "    voltage_control_pct = [double]::Parse([string]$gp.GpuVoltageControlPercent, [Globalization.CultureInfo]::InvariantCulture)",
    "    clock_offset_mhz = [double]::Parse([string]$gp.GpuClockOffset, [Globalization.CultureInfo]::InvariantCulture)",
    "    memory_offset_mhz = [double]::Parse([string]$gp.MemoryClockOffset, [Globalization.CultureInfo]::InvariantCulture)",
    "    fan0_auto = [bool]::Parse([string]$gp.GpuFan0SpeedAuto)",
    "    fan0_speed_pct = [double]::Parse([string]$gp.GpuFan0Speed, [Globalization.CultureInfo]::InvariantCulture)",
    "  }",
    "}",
    "[pscustomobject]@{ found = $true; path = $path; hotkeys = $hotkeys; hotkey_details = $details; profiles = $profiles } | ConvertTo-Json -Depth 6 -Compress"
  ].join("\n");

  const { stdout } = await runPowerShell(script);
  let parsed;
  try {
    parsed = JSON.parse(stdout.trim());
  } catch {
    return {
      found: false,
      path: userConfigPath,
      hotkeys: {},
      hotkey_details: {},
      profiles: [],
      error: `unexpected PowerShell output: ${stdout.trim()}`
    };
  }

  parsed.profiles = (parsed.profiles || []).map((profile) => ({
    ...profile,
    index: profile.index === 4294967295 ? -1 : profile.index
  }));
  return parsed;
}

function run(command, args, timeout = 15000) {
  return new Promise((resolve, reject) => {
    execFile(
      command,
      args,
      { windowsHide: true, timeout, maxBuffer: 4 * 1024 * 1024 },
      (error, stdout, stderr) => {
        if (error) {
          const details = (stderr || stdout || error.message).trim();
          reject(new Error(`${command} failed: ${details}`));
          return;
        }
        resolve({ stdout: stdout || "", stderr: stderr || "" });
      }
    );
  });
}

function runPowerShell(script, timeout = 15000) {
  return run(
    "powershell.exe",
    ["-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script],
    timeout
  );
}

function numberOrString(value) {
  const trimmed = String(value ?? "").trim();
  if (trimmed === "" || /^\[?N\/A\]?$/i.test(trimmed)) return trimmed || null;
  const num = Number(trimmed);
  return Number.isFinite(num) ? num : trimmed;
}

async function queryGpu(fields) {
  const { stdout } = await run("nvidia-smi", [
    `--query-gpu=${fields.join(",")}`,
    "--format=csv,noheader,nounits"
  ]);
  const rows = stdout
    .trim()
    .split(/\r?\n/)
    .filter((line) => line.trim() !== "");
  return rows.map((line) => {
    const values = line.split(",").map((value) => value.trim());
    const row = {};
    fields.forEach((field, index) => {
      row[field] = numberOrString(values[index]);
    });
    return row;
  });
}

async function gpuStatus() {
  const fields = [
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
    "memory.total"
  ];
  const [row] = await queryGpu(fields);
  if (!row) throw new Error("nvidia-smi returned no GPU rows");

  const limit = typeof row["power.limit"] === "number" ? row["power.limit"] : null;
  const defaultLimit =
    typeof row["power.default_limit"] === "number" ? row["power.default_limit"] : null;

  return {
    timestamp: new Date().toISOString(),
    gpu: {
      name: row.name,
      driver: String(row.driver_version ?? ""),
      vbios: String(row.vbios_version ?? ""),
      pstate: row.pstate,
      power: {
        draw_w: row["power.draw"],
        limit_w: limit,
        default_limit_w: defaultLimit,
        max_limit_w: row["power.max_limit"],
        limit_pct_of_default:
          limit && defaultLimit ? Number(((limit / defaultLimit) * 100).toFixed(1)) : null
      },
      clocks_mhz: {
        graphics: row["clocks.current.graphics"],
        memory: row["clocks.current.memory"],
        max_graphics: row["clocks.max.graphics"]
      },
      temperature_c: row["temperature.gpu"],
      fan_pct: row["fan.speed"],
      utilization_pct: row["utilization.gpu"],
      memory_mb: {
        used: row["memory.used"],
        total: row["memory.total"]
      }
    }
  };
}

function isActive(value) {
  const text = String(value ?? "").trim().toLowerCase();
  if (!text) return false;
  if (text === "0" || text === "not active" || text === "false") return false;
  if (/^0x0+$/.test(text)) return false;
  return true;
}

async function gpuThrottle() {
  const reasonFields = [
    "clocks_throttle_reasons.gpu_idle",
    "clocks_throttle_reasons.sw_power_cap",
    "clocks_throttle_reasons.hw_slowdown",
    "clocks_throttle_reasons.hw_thermal_slowdown",
    "clocks_throttle_reasons.hw_power_brake_slowdown",
    "clocks_throttle_reasons.sw_thermal_slowdown",
    "clocks_throttle_reasons.sync_boost"
  ];
  const fields = ["clocks_throttle_reasons.active", ...reasonFields];
  const [row] = await queryGpu(fields);
  if (!row) throw new Error("nvidia-smi returned no throttle rows");

  const reasons = {};
  for (const field of reasonFields) {
    reasons[field.replace("clocks_throttle_reasons.", "")] = isActive(row[field]);
  }

  return {
    timestamp: new Date().toISOString(),
    active_bitmask: row["clocks_throttle_reasons.active"],
    reasons,
    active: Object.entries(reasons)
      .filter(([, value]) => value)
      .map(([key]) => key)
  };
}

async function px1Status() {
  const config = loadConfig();
  const exe = config.precisionX1.exe;
  const installDir = config.precisionX1.installDir;
  const escapedExe = exe.replace(/'/g, "''");
  const script = [
    `$exe = '${escapedExe}'`,
    "$proc = Get-Process -Name PrecisionX_x64 -ErrorAction SilentlyContinue | Select-Object -First 1",
    "$version = if (Test-Path -LiteralPath $exe) { (Get-Item -LiteralPath $exe).VersionInfo.FileVersion } else { $null }",
    "$serverElevated = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)",
    "$procPath = if ($proc) { try { $proc.Path } catch { $null } } else { $null }",
    "[pscustomobject]@{",
    "  installed = (Test-Path -LiteralPath $exe)",
    "  version = $version",
    "  running = [bool]$proc",
    "  pid = if ($proc) { $proc.Id } else { $null }",
    "  window_title = if ($proc) { $proc.MainWindowTitle } else { $null }",
    "  window_handle = if ($proc) { $proc.MainWindowHandle } else { $null }",
    "  server_elevated = [bool]$serverElevated",
    "  px1_path = $procPath",
    "  px1_elevated = if ($proc) { -not [bool]$procPath } else { $null }",
    "} | ConvertTo-Json -Compress"
  ].join("\n");
  const { stdout } = await runPowerShell(script);
  let processInfo;
  try {
    processInfo = JSON.parse(stdout.trim());
  } catch {
    throw new Error(`unexpected PowerShell output: ${stdout.trim()}`);
  }

  const settings = await readPx1Settings();
  const px1Hotkeys = settings.hotkeys || {};
  const codedSlots = Object.keys(config.precisionX1.profileHotkeys);
  const missingHotkeys = settings.found
    ? codedSlots.filter((slot) => px1Hotkeys[slot] !== true)
    : [];
  const readySlots = codedSlots.filter((slot) => px1Hotkeys[slot] === true);

  return {
    ...processInfo,
    install_dir: installDir,
    config_path: CONFIG_PATH,
    profile_hotkeys: config.precisionX1.profileHotkeys,
    px1_hotkeys: px1Hotkeys,
    px1_hotkey_details: settings.hotkey_details || {},
    px1_user_config: settings.path,
    px1_profiles: settings.profiles || [],
    hotkeys_ready: settings.found ? missingHotkeys.length === 0 : null,
    ready_profiles: readySlots,
    missing_hotkeys: missingHotkeys,
    note:
      "Precision X1 has no public API; this server does not write the V/F curve. " +
      "It sends keys to PX1's low-level keyboard hook, so the profile needs a hotkey " +
      "assigned inside Precision X1 (Settings > Hotkeys)."
  };
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function compactGpu() {
  const status = await gpuStatus();
  return {
    power_limit_w: status.gpu.power.limit_w,
    power_draw_w: status.gpu.power.draw_w,
    pstate: status.gpu.pstate,
    temperature_c: status.gpu.temperature_c,
    clocks_graphics_mhz: status.gpu.clocks_mhz.graphics,
    fan_pct: status.gpu.fan_pct
  };
}

const VK_MODIFIERS = { ctrl: 0x11, control: 0x11, alt: 0x12, shift: 0x10 };

function parseHotkey(hotkey) {
  const parts = String(hotkey)
    .toLowerCase()
    .split("+")
    .map((part) => part.trim())
    .filter(Boolean);
  const modifiers = [];
  let key = null;

  for (const part of parts) {
    if (VK_MODIFIERS[part]) {
      modifiers.push(VK_MODIFIERS[part]);
    } else if (key === null) {
      key = part;
    } else {
      throw new Error(`invalid hotkey: ${hotkey}`);
    }
  }

  if (!key) throw new Error(`invalid hotkey: ${hotkey}`);
  if (modifiers.length === 0) throw new Error(`hotkey must include a modifier: ${hotkey}`);

  let vk;
  if (/^[0-9]$/.test(key)) {
    vk = 0x30 + Number(key);
  } else if (/^f([1-9]|1[0-2])$/.test(key)) {
    vk = 0x6f + Number(key.slice(1));
  } else {
    throw new Error(`unsupported hotkey key: ${key} (use 0-9 or F1-F12)`);
  }

  return { modifiers: [...new Set(modifiers)], vk, original: hotkey };
}

async function sendHotkey(hotkey) {
  const parsed = parseHotkey(hotkey);
  const lines = [
    "$sig = @\"",
    "using System;",
    "using System.Runtime.InteropServices;",
    "public static class Px1Keys {",
    "  [DllImport(\"user32.dll\")] public static extern void keybd_event(byte bVk, byte bScan, uint dwFlags, UIntPtr dwExtraInfo);",
    "}",
    "\"@",
    "Add-Type -TypeDefinition $sig",
    "function Down([byte]$vk) { [Px1Keys]::keybd_event($vk, 0, 0, [UIntPtr]::Zero) }",
    "function Up([byte]$vk) { [Px1Keys]::keybd_event($vk, 0, 2, [UIntPtr]::Zero) }"
  ];
  for (const modifier of parsed.modifiers) {
    lines.push(`Down ${modifier}`);
    lines.push("Start-Sleep -Milliseconds 20");
  }
  lines.push(`Down ${parsed.vk}`);
  lines.push("Start-Sleep -Milliseconds 30");
  lines.push(`Up ${parsed.vk}`);
  for (const modifier of [...parsed.modifiers].reverse()) {
    lines.push(`Up ${modifier}`);
  }
  lines.push("Start-Sleep -Milliseconds 30");

  await runPowerShell(lines.join("\n"));
  return parsed;
}

const server = new McpServer({
  name: "px1-mcp",
  version: "0.2.0"
});

server.registerTool(
  "gpu_status",
  {
    title: "GPU status",
    description:
      "Read NVIDIA GPU telemetry: power draw/limit, clocks, temperature, fan, utilization and memory.",
    inputSchema: {}
  },
  async () => ({
    content: [{ type: "text", text: JSON.stringify(await gpuStatus(), null, 2) }]
  })
);

server.registerTool(
  "gpu_throttle",
  {
    title: "GPU throttle reasons",
    description:
      "Read the active NVIDIA clock throttle reasons (power cap, thermal, idle, etc.).",
    inputSchema: {}
  },
  async () => ({
    content: [{ type: "text", text: JSON.stringify(await gpuThrottle(), null, 2) }]
  })
);

server.registerTool(
  "px1_status",
  {
    title: "Precision X1 status",
    description:
      "Check Precision X1 install/run state, elevation, saved profiles and the hotkeys actually assigned inside Precision X1.",
    inputSchema: {}
  },
  async () => ({
    content: [{ type: "text", text: JSON.stringify(await px1Status(), null, 2) }]
  })
);

server.registerTool(
  "px1_apply_profile",
  {
    title: "Apply Precision X1 profile",
    description:
      "Send the configured Precision X1 profile hotkey. Requires confirm=true. " +
      "The profile (including any undervolt curve) must already exist in Precision X1.",
    inputSchema: {
      profile: z.number().int().min(0).max(9).describe("Precision X1 profile slot 0-9"),
      confirm: z
        .boolean()
        .optional()
        .default(false)
        .describe("Set true to actually send the hotkey; false returns a dry-run warning")
    }
  },
  async ({ profile, confirm }) => {
    const config = loadConfig();
    const hotkey = config.precisionX1.profileHotkeys[String(profile)];
    if (!hotkey) {
      throw new Error(`profile ${profile} has no hotkey configured in ${CONFIG_PATH}`);
    }

    const status = await px1Status();
    if (!status.running) {
      throw new Error("Precision X1 is not running; open it before applying a profile");
    }

    const assigned = status.px1_hotkeys?.[String(profile)];
    if (confirm && status.px1_user_config && assigned === false) {
      throw new Error(
        `Precision X1 has no hotkey assigned to profile ${profile}. ` +
          `Open Precision X1 > Settings > Hotkeys and bind ${hotkey} to it, then retry.`
      );
    }

    const preflight = {
      px1_running: status.running,
      px1_elevated: status.px1_elevated,
      server_elevated: status.server_elevated,
      px1_hotkey_assigned: assigned ?? null,
      saved_profiles: status.px1_profiles?.length ?? 0
    };

    if (!confirm) {
      return {
        content: [
          {
            type: "text",
            text: JSON.stringify(
              {
                applied: false,
                dry_run: true,
                ready: assigned !== false,
                profile,
                hotkey,
                preflight,
                warning:
                  assigned === false
                    ? `Precision X1 has no hotkey assigned to profile ${profile}. ` +
                      `Bind ${hotkey} in Precision X1 > Settings > Hotkeys before using confirm=true.`
                    : "No keys were sent. Re-run with confirm=true after verifying the hotkey in Precision X1."
              },
              null,
              2
            )
          }
        ]
      };
    }

    const before = await compactGpu();
    const parsed = await sendHotkey(hotkey);
    await sleep(500);
    let after = await compactGpu();
    if (after.power_limit_w === before.power_limit_w) {
      await sleep(800);
      after = await compactGpu();
    }

    const powerLimitChanged = after.power_limit_w !== before.power_limit_w;
    return {
      content: [
        {
          type: "text",
          text: JSON.stringify(
            {
              hotkey_sent: true,
              applied: powerLimitChanged ? true : null,
              power_limit_changed: powerLimitChanged,
              profile,
              hotkey,
              sent: { modifiers: parsed.modifiers, vk: `0x${parsed.vk.toString(16)}` },
              preflight,
              gpu_before: before,
              gpu_after: after,
              note: powerLimitChanged
                ? "Power limit changed, so the profile took effect."
                : "No power-limit change observed. The profile may only alter the V/F curve, " +
                  "which nvidia-smi does not expose; verify clocks/temperature under load."
            },
            null,
            2
          )
        }
      ]
    };
  }
);

server.registerTool(
  "px1_profiles",
  {
    title: "Precision X1 profiles",
    description:
      "Read the profile slots and hotkey assignments stored in Precision X1's own user.config.",
    inputSchema: {}
  },
  async () => {
    const config = loadConfig();
    const settings = await readPx1Settings();
    const px1Hotkeys = settings.hotkeys || {};
    const codedSlots = Object.keys(config.precisionX1.profileHotkeys);
    const readySlots = codedSlots.filter((slot) => px1Hotkeys[slot] === true);
    return {
      content: [
        {
          type: "text",
          text: JSON.stringify(
            {
              found: settings.found,
              user_config: settings.path,
              profiles: settings.profiles || [],
              px1_hotkeys: px1Hotkeys,
              px1_hotkey_details: settings.hotkey_details || {},
              mcp_hotkeys: config.precisionX1.profileHotkeys,
              ready_profiles: readySlots,
              missing_hotkeys: settings.found
                ? codedSlots.filter((slot) => px1Hotkeys[slot] !== true)
                : []
            },
            null,
            2
          )
        }
      ]
    };
  }
);

server.registerTool(
  "px1_hotkeys",
  {
    title: "Precision X1 profile hotkeys",
    description:
      "Compare the hotkeys this server sends with the hotkeys actually assigned inside Precision X1.",
    inputSchema: {}
  },
  async () => {
    const config = loadConfig();
    const settings = await readPx1Settings();
    const px1Hotkeys = settings.hotkeys || {};
    const codedSlots = Object.keys(config.precisionX1.profileHotkeys);
    const missing = settings.found
      ? codedSlots.filter((slot) => px1Hotkeys[slot] !== true)
      : [];
    const readySlots = codedSlots.filter((slot) => px1Hotkeys[slot] === true);
    return {
      content: [
        {
          type: "text",
          text: JSON.stringify(
            {
              config_path: CONFIG_PATH,
              px1_user_config: settings.path,
              mcp_hotkeys: config.precisionX1.profileHotkeys,
              px1_hotkeys: px1Hotkeys,
              hotkeys_ready: settings.found ? missing.length === 0 : null,
              ready_profiles: readySlots,
              missing_hotkeys: missing
            },
            null,
            2
          )
        }
      ]
    };
  }
);

console.error(`px1-mcp: config ${CONFIG_PATH}`);
await server.connect(new StdioServerTransport());
