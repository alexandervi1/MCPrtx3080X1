# px1-mcp

Servidor **MCP** (Model Context Protocol) local para Windows que expone telemetría NVIDIA y
perfiles de **EVGA Precision X1** a agentes como [omp](https://github.com/can1357/oh-my-pi).

Precision X1 no tiene API pública, CLI ni IPC documentado. Este servidor **no escribe** la curva
V/F, el voltaje ni el BIOS: lee telemetría real con `nvidia-smi`, lee el estado real de Precision X1
desde su `user.config`, y aplica perfiles ya guardados enviando el hotkey global que tú asignaste
dentro de Precision X1.

```
┌──────────────┐   stdio (MCP)   ┌──────────────┐   nvidia-smi    ┌────────────┐
│  Agente/omp  │ ──────────────► │   px1-mcp    │ ──────────────► │ NVIDIA GPU │
└──────────────┘                 │  (Node.js)   │                 └────────────┘
                                 │              │   keybd_event   ┌────────────┐
                                 │              │ ──────────────► │ Precision  │
                                 │              │   user.config   │ X1 (GUI)   │
                                 │              │ ◄────────────── │            │
                                 └──────────────┘                 └────────────┘
```

## Qué resuelve

- Saber qué está haciendo la GPU: potencia, límite, clocks, temperatura, ventilador, VRAM y motivos
  de throttling (`gpu_status`, `gpu_throttle`).
- Saber si Precision X1 está instalado/corriendo, si está elevado, qué perfiles hay guardados y qué
  hotkeys tiene asignados de verdad (`px1_status`, `px1_profiles`, `px1_hotkeys`).
- Cambiar entre perfiles guardados de forma controlada, con preflight y verificación del efecto
  (`px1_apply_profile`).

## Qué no hace (por diseño)

- **No** crea ni edita la curva V/F, el voltaje, el power limit ni el BIOS.
- **No** controla los sliders de Precision X1 por UI Automation: es frágil y puede aplicar valores
  incorrectos.
- **No** inventa hotkeys: si Precision X1 no tiene un hotkey asignado, el servidor se niega a enviar
  teclas y te dice exactamente qué falta.
- **No** ejecuta comandos arbitrarios: `nvidia-smi` se invoca con campos fijos y PowerShell solo con
  scripts fijos del propio servidor.

## Requisitos

| Componente | Versión / nota |
|---|---|
| Windows | 10 u 11, x64 |
| Node.js | 20+ (probado con Node 24) |
| NVIDIA | driver con `nvidia-smi` en `PATH` |
| EVGA Precision X1 | 1.3.7+ instalado y corriendo en la bandeja |
| Agente MCP | omp, Claude Desktop, u otro cliente MCP con transporte stdio |

## Instalación

```powershell
git clone https://github.com/alexandervi1/MCPrtx3080X1.git
cd MCPrtx3080X1
npm install
node test-client.mjs
```

`node test-client.mjs` abre el servidor por stdio, lista las 6 herramientas y ejecuta todas las de
lectura más un dry-run de `px1_apply_profile`. No envía teclas.

## Registro en omp

### Global (todos los proyectos)

Edita `~/.omp/agent/mcp.json` (en Windows: `C:\Users\<usuario>\.omp\agent\mcp.json`):

```json
{
  "mcpServers": {
    "px1": {
      "command": "C:\\Program Files\\nodejs\\node.exe",
      "args": ["C:\\ruta\\a\\MCPrtx3080X1\\server.js"],
      "cwd": "C:\\ruta\\a\\MCPrtx3080X1",
      "env": {
        "PX1_MCP_CONFIG": "C:\\ruta\\a\\MCPrtx3080X1\\px1-mcp.config.json"
      }
    }
  }
}
```

Sustituye `C:\\ruta\\a\\MCPrtx3080X1` por la ruta real (`pwd` en PowerShell). `command` debe ser la
ruta absoluta de `node.exe` (`where.exe node`).

### Por proyecto

Crea `.mcp.json` en la raíz del proyecto con el mismo bloque `mcpServers`.

Reinicia el agente (o recarga MCP) para que aparezcan las herramientas `px1_*`. Comprueba con:

```powershell
omp mcp list
```

## Configurar Precision X1 (una vez)

1. Crea el perfil seguro: **Power Target ≈70 %** y la curva que quieras (p. ej. 0.875 V @ 1860 MHz).
   Guárdalo en un slot (el slot 0 del `user.config`).
2. Crea un segundo perfil con **Power Target 100 %** para cuando tengas una fuente adecuada.
3. Abre **Settings → Hotkeys** y asigna a cada slot el hotkey del mapa del servidor:
   `Ctrl+Alt+0` para el slot 0, `Ctrl+Alt+1` para el slot 1, etc.
4. Pulsa **OK**. Precision X1 guarda los hotkeys en su `user.config` al momento.
5. Deja Precision X1 corriendo en la bandeja.

> **Importante:** el hotkey debe existir **dentro de Precision X1**. El mapa del servidor solo dice
> qué teclas enviar; no crea la asignación.

Verifica que el servidor ve la asignación:

```text
px1_profiles  →  ready_profiles: ["0"]
```

## Configuración del servidor

`px1-mcp.config.json`, junto a `server.js` (o la ruta de `PX1_MCP_CONFIG`):

```json
{
  "precisionX1": {
    "installDir": "C:\\Program Files\\EVGA\\Precision X1",
    "exe": "C:\\Program Files\\EVGA\\Precision X1\\PrecisionX_x64.exe",
    "userConfigPath": null,
    "profileHotkeys": {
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
}
```

| Clave | Uso |
|---|---|
| `installDir` / `exe` | Detección de instalación y versión de Precision X1. |
| `userConfigPath` | Ruta explícita a `user.config`. `null` = autodetección en `%LOCALAPPDATA%`. |
| `profileHotkeys` | Slot (`0`–`9`) → combinación que envía el servidor. |

Hotkeys aceptados: uno o más modificadores `ctrl`, `alt`, `shift` y **una** tecla `0`–`9` o
`F1`–`F12`. Cualquier otra cadena se rechaza antes de tocar el teclado.

Variable opcional:

```powershell
$env:PX1_MCP_CONFIG = "D:\configs\px1-mcp.config.json"
```

## Herramientas

| Herramienta | Tipo | Entrada | Qué devuelve |
|---|---|---|---|
| `gpu_status` | lectura | `{}` | Potencia, límite, clocks, temperatura, ventilador, uso y VRAM. |
| `gpu_throttle` | lectura | `{}` | Bitmask y motivos activos de throttling. |
| `px1_status` | lectura | `{}` | Instalación, ejecución, PID, elevación, perfiles y hotkeys reales. |
| `px1_profiles` | lectura | `{}` | Perfiles guardados y comparación de hotkeys MCP ↔ Precision X1. |
| `px1_hotkeys` | lectura | `{}` | Solo el mapa y la readiness de hotkeys. |
| `px1_apply_profile` | escritura | `{ profile: 0-9, confirm?: bool }` | Dry-run o envío del hotkey + efecto observado. |

### `gpu_status`

Campos fijos de `nvidia-smi` (`--format=csv,noheader,nounits`), normalizados a números cuando
aplica:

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

`limit_pct_of_default` es el power target efectivo respecto al límite de fábrica. Sirve para
verificar que un perfil se aplicó.

### `gpu_throttle`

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

### `px1_status`

```json
{
  "installed": true,
  "version": "1.3.7.0",
  "running": true,
  "pid": 11764,
  "window_title": "",
  "window_handle": 0,
  "server_elevated": false,
  "px1_path": null,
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
  "missing_hotkeys": ["0", "1", "2", "3", "4", "5", "6", "7", "8", "9"],
  "note": "Precision X1 has no public API; ..."
}
```

- `px1_path: null` con `px1_elevated: true` significa que el proceso está elevado y el servidor no
  puede leer su ruta. Es normal y esperado.
- `hotkeys_ready` es `true` solo si **todos** los slots del mapa tienen hotkey asignado. Para saber
  qué slots concretos están listos usa `ready_profiles`.

### `px1_profiles`

Añade a `px1_status` la comparación explícita y los detalles XML de cada hotkey:

```json
{
  "found": true,
  "user_config": "C:\\Users\\<usuario>\\AppData\\Local\\EVGA_Co.,_Ltd\\...\\user.config",
  "profiles": [ { "index": 0, "power_target_pct": 70.316, "temp_target_c": 75.74609, "...": "..." } ],
  "px1_hotkeys": { "0": false, "1": false, "...": false },
  "px1_hotkey_details": { "0": "", "1": "", "...": "" },
  "mcp_hotkeys": { "0": "ctrl+alt+0", "1": "ctrl+alt+1", "...": "..." },
  "ready_profiles": [],
  "missing_hotkeys": ["0", "1", "..."]
}
```

`index: -1` es la entrada de ajustes por defecto de Precision X1 (no es un slot guardado).

### `px1_hotkeys`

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

### `px1_apply_profile`

Entrada:

```json
{ "profile": 1, "confirm": false }
```

Sin `confirm` (dry-run, no envía teclas):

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

Con `confirm: true`:

1. Rechaza la llamada si Precision X1 no está corriendo o si ese slot no tiene hotkey asignado.
2. Lee `power.limit` antes.
3. Envía `keybd_event` (modificadores ↓, tecla ↓/↑, modificadores ↑).
4. Relee `power.limit` a los 500 ms y, si no cambió, a los 1300 ms.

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

`applied: null` + `power_limit_changed: false` significa que no hubo cambio observable. El perfil
pudo tocar solo la curva V/F, que `nvidia-smi` no expone; verifica con carga real.

## Flujos típicos

**Verificar el estado antes de tocar nada**

```text
px1_status
gpu_status
gpu_throttle
px1_profiles
```

**Aplicar el perfil seguro y comprobarlo**

```text
px1_apply_profile(profile=0, confirm=false)   # revisa preflight
px1_apply_profile(profile=0, confirm=true)
gpu_status                                     # power.limit y limit_pct_of_default
```

**Volver al perfil de 100 % (solo con fuente adecuada)**

```text
px1_apply_profile(profile=1, confirm=true)
gpu_status
gpu_throttle
```

## Seguridad

- Enviar un hotkey global afecta a la ventana que tenga el foco si el mapping está mal. Verifica con
  `px1_profiles` / `px1_hotkeys` antes de `confirm=true`.
- `confirm=true` exige que el hotkey exista dentro de Precision X1; si falta, falla **antes** de
  enviar teclas.
- Toda la escritura se limita a pulsaciones de teclado. No hay escritura de archivos de Precision X1,
  ni de registro, ni de BIOS.
- El servidor no necesita elevación. Precision X1 puede estar elevado; según los símbolos del binario
  usa un hook `WH_KEYBOARD_LL`, que recibe la entrada inyectada. El resultado real se valida
  comparando el power limit, no se asume.
- Si un perfil cambia solo la curva V/F, el efecto no es visible por `nvidia-smi`; el servidor lo
  reporta como no observado en lugar de mentir con `applied: true`.

## Solución de problemas

Guía completa en [`docs/TROUBLESHOOTING.md`](docs/TROUBLESHOOTING.md). Los casos más comunes:

| Síntoma | Causa | Arreglo |
|---|---|---|
| `px1_status.installed: false` | Ruta del ejecutable distinta | Ajusta `precisionX1.exe` en la config. |
| `px1_status.running: false` | PX1 cerrado o sin bandeja | Abre Precision X1 y déjalo en la bandeja. |
| `px1_user_config: null` | No se encontró `user.config` | Ejecuta PX1 una vez o define `userConfigPath`. |
| `ready_profiles: []` | Sin hotkeys en PX1 | Settings → Hotkeys → asigna y pulsa OK. |
| `confirm=true` lanza "no hotkey assigned" | Preflight correcto | Asigna el hotkey de ese slot. |
| `applied: null` | Sin cambio de power limit | Perfil solo V/F; valida bajo carga o revisa el perfil. |
| `nvidia-smi no encontrado` | Driver/PATH | Reinstala el driver o añade `nvidia-smi` al PATH. |

## Cómo funciona

- **Telemetría:** `nvidia-smi --query-gpu=...` con una lista fija de campos.
- **Estado de Precision X1:** proceso vía PowerShell + lectura del `user.config` real (los hotkeys
  viven ahí como `Profile_Hotkey0`…`Profile_Hotkey9`).
- **Cambio de perfil:** `keybd_event` vía PowerShell (`user32.dll`), con modificadores y VK
  validados; nunca una cadena arbitraria.
- **Verificación:** `power.limit` antes/después con reintento; sin cambio, no se declara aplicado.

Detalles de diseño, límites y decisiones en [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md).

## Desarrollo

```powershell
node --check server.js     # sintaxis
node test-client.mjs       # integración real contra PX1 + GPU
```

Estructura:

```
.
├── server.js               # servidor MCP y lógica
├── test-client.mjs         # cliente stdio de integración
├── px1-mcp.config.json     # mapa de perfiles/hotkeys
├── docs/
│   ├── ARCHITECTURE.md
│   └── TROUBLESHOOTING.md
└── CHANGELOG.md
```

### ¿Por qué Node y no Go?

Node ya es el runtime del agente MCP en este equipo, el SDK oficial está en TypeScript y el servidor
son ~650 líneas sin estado. Go aportaría un binario único y menos dependencias de runtime, pero
obligaría a reimplementar y re-verificar el protocolo, el parseo XML y la inyección Win32. El coste
no compensa hoy; el análisis completo está en `docs/ARCHITECTURE.md`.

## Limitaciones

- Windows únicamente (`nvidia-smi`, PowerShell, `user32.dll`).
- No crea perfiles ni curvas: eso se hace en la GUI de Precision X1.
- Un hotkey no asignado en PX1 no se puede detectar desde fuera salvo leyendo `user.config`; por eso
  la autodetección depende del perfil de Windows que ejecutó PX1.
- La verificación de efecto se basa en el power limit. Cambios puramente de curva no son visibles.

## Licencia

Sin licencia definida todavía. Si vas a reutilizar el código, abre un issue o pide una licencia
explícita antes de distribuirlo.
