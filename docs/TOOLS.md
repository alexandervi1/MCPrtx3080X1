# Contratos de las tools

Todas las tools hablan MCP por stdio. El resultado es un bloque de texto con JSON indentado; los
errores de negocio llegan como `isError: true` con el mensaje en texto, no como error de protocolo.

- Timestamps: UTC, formato `2006-01-02T15:04:05.000Z`.
- Valores no disponibles: `null` (o el string crudo de `nvidia-smi` cuando aplica).
- Slots de perfil: `0`–`9`.

## `gpu_status`

Entrada: `{}`.

```json
{
  "timestamp": "2026-11-28T05:03:06.641Z",
  "gpu": {
    "name": "NVIDIA GeForce RTX 3080",
    "driver": "621.4",
    "vbios": "94.02.42.80.16",
    "pstate": "P8",
    "power": {
      "draw_w": 57.7,
      "limit_w": 267.2,
      "default_limit_w": 380,
      "max_limit_w": 400,
      "limit_pct_of_default": 70.3
    },
    "clocks_mhz": { "graphics": 210, "memory": 405, "max_graphics": 2115 },
    "temperature_c": 42.09,
    "fan_pct": 0,
    "utilization_pct": 4,
    "memory_mb": { "used": 1311, "total": 10240 }
  }
}
```

`limit_w`, `default_limit_w` y `max_limit_w` son números o `null`. `limit_pct_of_default` se calcula
solo cuando `limit_w` y `default_limit_w` son numéricos.

## `gpu_throttle`

Entrada: `{}`.

```json
{
  "timestamp": "2026-11-28T05:03:06.680Z",
  "active_bitmask": 1,
  "reasons": {
    "gpu_idle": true,
    "sw_power_cap": false,
    "hw_slowdown": false,
    "hw_thermal_slowdown": false,
    "hw_power_brake_slowdown": false,
    "sw_thermal_slowdown": false,
    "sync_boost": false
  },
  "active": ["gpu_idle"]
}
```

`active_bitmask` es numérico: `0x0000000000000001` se publica como `1`. `[N/A]` cuenta como inactivo.

## `px1_status`

Entrada: `{}`.

```json
{
  "installed": true,
  "version": "1.3.7.0",
  "running": true,
  "pid": 11764,
  "window_title": "",
  "window_handle": 0,
  "server_elevated": false,
  "px1_path": "C:\\Program Files\\EVGA\\Precision X1\\PrecisionX_x64.exe",
  "px1_elevated": true,
  "install_dir": "C:\\Program Files\\EVGA\\Precision X1",
  "config_path": "C:\\ruta\\px1-mcp.config.json",
  "profile_hotkeys": { "0": "ctrl+alt+0" },
  "px1_hotkeys": { "0": false },
  "px1_hotkey_details": { "0": "" },
  "px1_user_config": "C:\\Users\\<usuario>\\AppData\\Local\\EVGA_Co.,_Ltd\\...\\user.config",
  "px1_profiles": [
    {
      "index": 0,
      "power_target_pct": 70.316,
      "temp_target_c": 75.74609,
      "voltage_control_pct": 0,
      "clock_offset_mhz": 0,
      "memory_offset_mhz": 0,
      "fan0_auto": false,
      "fan0_speed_pct": 0
    }
  ],
  "hotkeys_ready": false,
  "ready_profiles": [],
  "missing_hotkeys": ["0"],
  "note": "Precision X1 has no public API; ..."
}
```

- `px1_elevated` compara el nivel de integridad del token de PX1 con el del servidor. Puede ser
  `true` aunque `px1_path` sea legible (`PROCESS_QUERY_LIMITED_INFORMATION`).
- `window_title` / `window_handle`: `null` si PX1 no corre; `""` / `0` si corre sin una ventana
  principal visible.
- `px1_user_config_error` aparece si una ruta resuelta (autodetectada o forzada) no se puede
  leer/parsear. Si la autodetección no encuentra ningún archivo, el campo no aparece.
- Sin `user.config`: `hotkeys_ready` es `null` y `ready_profiles`/`missing_hotkeys` son `[]`
  (readiness desconocida, no "faltan todos"). Con un archivo ilegible, `hotkeys_ready` también es
  `null` y las listas quedan vacías, pero `px1_user_config_error` explica el motivo.
- `index: -1` es la entrada de ajustes por defecto de PX1, no un slot guardado.

## `px1_profiles`

Entrada: `{}`.

```json
{
  "found": true,
  "user_config": "C:\\Users\\<usuario>\\AppData\\Local\\EVGA_Co.,_Ltd\\...\\user.config",
  "profiles": [ { "index": 0, "power_target_pct": 70.316, "...": "..." } ],
  "px1_hotkeys": { "0": false, "1": false, "...": false },
  "px1_hotkey_details": { "0": "", "1": "", "...": "" },
  "mcp_hotkeys": { "0": "ctrl+alt+0", "1": "ctrl+alt+1", "...": "..." },
  "ready_profiles": [],
  "missing_hotkeys": ["0", "1", "..."]
}
```

Sin `user.config`: `found: false`, `user_config: null`, `profiles: []`,
`ready_profiles: []`, `missing_hotkeys: []`. Si la autodetección no encontró nada, no hay
`px1_user_config_error`; si `userConfigPath` apunta a un archivo ilegible, el campo aparece con el
motivo.

## `px1_hotkeys`

Entrada: `{}`.

```json
{
  "config_path": "C:\\ruta\\px1-mcp.config.json",
  "px1_user_config": "C:\\Users\\<usuario>\\AppData\\Local\\...\\user.config",
  "mcp_hotkeys": { "0": "ctrl+alt+0" },
  "px1_hotkeys": { "0": false },
  "hotkeys_ready": false,
  "ready_profiles": [],
  "missing_hotkeys": ["0"]
}
```

## `px1_apply_profile`

Entrada:

```json
{ "profile": 1, "confirm": false }
```

`profile` es obligatorio (`0`–`9`); `confirm` es opcional y por defecto `false`.

### Dry-run

```json
{
  "applied": false,
  "dry_run": true,
  "ready": false,
  "profile": 1,
  "hotkey": "ctrl+alt+1",
  "preflight": {
    "px1_running": true,
    "px1_elevated": true,
    "server_elevated": false,
    "px1_hotkey_assigned": false,
    "saved_profiles": 2
  },
  "warning": "Precision X1 has no hotkey assigned to profile 1. Bind ctrl+alt+1 ..."
}
```

`preflight.px1_user_config_error` solo aparece si una ruta resuelta no se pudo leer/parsear. En ese
caso `px1_hotkey_assigned` es `false` y `ready` es `false`.

### Confirmado

1. Rechaza si PX1 no corre, el slot no está en `profileHotkeys` o el slot no tiene hotkey asignado.
2. Lee `power.limit`.
3. Inyecta con `SendInput`: modificadores ↓, tecla ↓/↑, modificadores ↑.
4. Relee a los 500 ms; si no cambió, reintenta a los 1300 ms.

```json
{
  "hotkey_sent": true,
  "applied": true,
  "power_limit_changed": true,
  "profile": 1,
  "hotkey": "ctrl+alt+1",
  "sent": { "modifiers": [17, 18], "vk": "0x31" },
  "preflight": { "...": "..." },
  "gpu_before": { "power_limit_w": 267.2, "...": "..." },
  "gpu_after": { "power_limit_w": 380, "...": "..." },
  "note": "Power limit changed, so the profile took effect."
}
```

`applied: null` + `power_limit_changed: false`: no hubo cambio observable. El perfil pudo tocar solo
la curva V/F.

### Errores

| Mensaje | Causa |
|---|---|
| `profile must be between 0 and 9` | Entrada inválida. |
| `profile N has no hotkey configured in ...` | Falta el slot en `profileHotkeys`. |
| `Precision X1 is not running; ...` | PX1 cerrado. |
| `Precision X1 has no hotkey assigned to profile N...` | Preflight con `confirm=true` y config legible. |
| `cannot verify Precision X1 profile N: ...` | `user.config` resuelto pero ilegible/parse error. |
| `SendInput inserted X of N events...` | UIPI/hook bloqueó la inyección. |

### `user.config` no disponible

Hay dos casos distintos:

- **La autodetección no encontró archivo**: `px1_user_config_error` está ausente,
  `px1_hotkey_assigned` es `null`, `ready` es `true` y `confirm=true` deja pasar (no se puede
  verificar). Úsalo solo si sabes que el hotkey existe en PX1.
- **`userConfigPath` apunta a un archivo ilegible**: `px1_user_config_error` está presente,
  `px1_hotkey_assigned` es `false`, `ready` es `false` y `confirm=true` falla con
  `cannot verify ...`.
