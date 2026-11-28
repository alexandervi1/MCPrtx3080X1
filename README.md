# px1-mcp

Servidor **MCP** local para Windows, escrito en **Go**, que expone telemetría NVIDIA y perfiles de
**EVGA Precision X1** a agentes como [omp](https://github.com/can1357/oh-my-pi).

Precision X1 no tiene API pública, CLI ni IPC documentado. Este servidor **no escribe** la curva V/F,
el voltaje ni el BIOS: lee telemetría con `nvidia-smi`, lee el estado real de Precision X1 desde su
`user.config`, y aplica perfiles ya guardados enviando el hotkey que tú asignaste dentro de PX1.

A diferencia de la versión 0.2 (Node.js + PowerShell), esta implementación es un **único `.exe`** que
usa APIs nativas de Windows: Toolhelp32, tokens de integridad, `version.dll` y `SendInput`.

```
┌──────────────┐   stdio (MCP)   ┌──────────────┐   nvidia-smi    ┌────────────┐
│  Agente/omp  │ ──────────────► │  px1-mcp.exe │ ──────────────► │ NVIDIA GPU │
└──────────────┘                 │     (Go)     │                 └────────────┘
                                 │              │   SendInput     ┌────────────┐
                                 │              │ ──────────────► │ Precision  │
                                 │              │   user.config   │ X1 (GUI)   │
                                 │              │ ◄────────────── │            │
                                 └──────────────┘                 └────────────┘
```

## Qué resuelve

- Telemetría estable: potencia, límite, clocks, temperatura, ventilador, VRAM y throttling.
- Estado real de PX1: instalación, ejecución, integridad, perfiles guardados y hotkeys asignados.
- Cambio entre perfiles guardados con **preflight** y **verificación** del efecto.

## Qué no hace (por diseño)

- No crea ni edita curvas V/F, voltaje, power limit ni BIOS.
- No controla la GUI por UI Automation: es frágil y puede aplicar valores peligrosos.
- No inventa hotkeys: si PX1 no tiene uno asignado, se niega a enviar teclas.
- No abre puertos, no usa red, no ejecuta comandos arbitrarios.

## Requisitos

| Componente | Versión |
|---|---|
| Windows | 10/11 x64 |
| Go (solo para compilar) | 1.26+ |
| NVIDIA | driver con `nvidia-smi` en `PATH` |
| EVGA Precision X1 | 1.3.7+ corriendo en la bandeja |
| Agente | cualquier cliente MCP con transporte stdio |

## Compilar e instalar

```powershell
git clone https://github.com/alexandervi1/MCPrtx3080X1.git
cd MCPrtx3080X1
go build -trimpath -ldflags "-s -w" -o px1-mcp.exe .
```

El binario resultante (~9 MB) no necesita Go, Node ni PowerShell en tiempo de ejecución.

Cada tag `v*` dispara `.github/workflows/release.yml`, que ejecuta tests, compila el `.exe`, verifica
`-version`, genera el SHA-256 y publica una release con `px1-mcp.exe`, `px1-mcp.exe.sha256` y
`px1-mcp.config.json`.

Instala una release sin compilar:

```powershell
gh release download v1.0.0 --pattern "px1-mcp.exe*"
./px1-mcp.exe -version
```

Comprueba el hash con `Get-FileHash px1-mcp.exe -Algorithm SHA256`.

Verifica sin agente:

```powershell
go test ./...                       # unitarios, sin hardware
go test -tags integration -v .      # contra PX1 + GPU reales
```

## Registro en omp

Edita `~/.omp/agent/mcp.json` (Windows: `C:\Users\<usuario>\.omp\agent\mcp.json`):

```json
{
  "mcpServers": {
    "px1": {
      "command": "C:\\ruta\\a\\MCPrtx3080X1\\px1-mcp.exe",
      "args": [],
      "cwd": "C:\\ruta\\a\\MCPrtx3080X1",
      "env": {
        "PX1_MCP_CONFIG": "C:\\ruta\\a\\MCPrtx3080X1\\px1-mcp.config.json"
      }
    }
  }
}
```

Reinicia el agente y comprueba con `omp mcp list`. El binario habla MCP por stdio; si lo ejecutas a
mano se queda esperando, lo cual es normal.

## Configurar Precision X1 (una vez)

1. Guarda el perfil seguro en un slot (power target ≈70 %, curva p. ej. 0.875 V @ 1860 MHz).
2. Guarda un segundo perfil si lo necesitas (100 % solo con fuente adecuada).
3. **Settings → Hotkeys**: asigna `Ctrl+Alt+0` al slot 0, `Ctrl+Alt+1` al slot 1, etc.
   PX1 captura la tecla que pulses: si usas el teclado numérico, el valor será `numpad0`.
   El `px1-mcp.config.json` incluido mapea el slot 0 a `ctrl+alt+numpad0`; cámbialo si PX1
   capturó la fila superior (`0`).
4. Pulsa OK. PX1 guarda los hotkeys en su `user.config`.
5. Deja PX1 en la bandeja.

El hotkey debe existir **dentro de PX1**; el mapa del servidor solo dice qué teclas enviar.

Comprueba:

```text
px1_profiles → ready_profiles: ["0"]
```

## Configuración

`px1-mcp.config.json`, junto al `.exe` (o `PX1_MCP_CONFIG`):

```json
{
  "precisionX1": {
    "installDir": "C:\\Program Files\\EVGA\\Precision X1",
    "exe": "C:\\Program Files\\EVGA\\Precision X1\\PrecisionX_x64.exe",
    "userConfigPath": "",
    "profileHotkeys": {
      "0": "ctrl+alt+numpad0",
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
| `installDir` / `exe` | Detección de PX1 y su versión. |
| `userConfigPath` | Ruta explícita; vacío = autodetección en `%LOCALAPPDATA%`. |
| `profileHotkeys` | Slot 0–9 → combinación enviada. |

Hotkeys: uno o más modificadores (`ctrl`, `alt`, `shift`) y una tecla `0`–`9`, `numpad0`–`numpad9`
(o `num0`–`num9`) o `F1`–`F12`.

## Herramientas

| Herramienta | Entrada | Devuelve |
|---|---|---|
| `gpu_status` | `{}` | Potencia, límite, clocks, temperatura, ventilador, uso, VRAM. |
| `gpu_throttle` | `{}` | Bitmask y motivos activos de throttling. |
| `px1_status` | `{}` | Instalación, ejecución, integridad, perfiles y hotkeys reales. |
| `px1_profiles` | `{}` | Perfiles guardados y comparación de hotkeys. |
| `px1_hotkeys` | `{}` | Readiness por slot. |
| `px1_apply_profile` | `{profile: 0-9, confirm?: bool}` | Dry-run o envío + efecto observado. |

Contratos completos, campos y ejemplos de salida: [`docs/TOOLS.md`](docs/TOOLS.md).

### `px1_apply_profile`

Sin `confirm` no envía teclas:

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

1. Rechaza si PX1 no corre o si el slot no tiene hotkey asignado.
2. Lee `power.limit` antes.
3. Inyecta el hotkey con `SendInput` (una sola llamada atómica).
4. Relee a los 500 ms; si no cambió, reintenta a los 1300 ms.
5. Devuelve `applied: true` solo si el límite cambió; si no, `applied: null`.

`applied: null` no es un fallo: el perfil pudo tocar solo la curva V/F, que `nvidia-smi` no expone.

## Flujos

```text
px1_status
gpu_status
gpu_throttle
px1_profiles
px1_apply_profile(profile=0, confirm=false)
px1_apply_profile(profile=0, confirm=true)
gpu_status
```

## Seguridad

- `confirm=true` exige hotkey asignado cuando `user.config` es legible; si falta, falla **antes** de inyectar.
- La única escritura son pulsaciones de teclado; no se toca `user.config`, registro ni BIOS.
- `SendInput` devuelve cuántos eventos insertó; si UIPI lo bloquea, el tool falla con el conteo.
- Si el perfil solo cambia la curva, el resultado honesto es "no observado", no un falso éxito.
- Si la autodetección no encuentra `user.config`, el preflight no puede verificar: `px1_hotkey_assigned`
  es `null`, `ready` es `true` y `confirm=true` deja pasar. Úsalo solo si sabes que el hotkey existe.
- Si `precisionX1.userConfigPath` apunta a un archivo ilegible, `px1_user_config_error` explica el
  motivo, `ready` es `false` y `confirm=true` falla con `cannot verify ...`.

## Documentación

- [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md): componentes, APIs nativas, integridad, decisiones.
- [`docs/TOOLS.md`](docs/TOOLS.md): contratos JSON completos de las seis tools.
- [`docs/TROUBLESHOOTING.md`](docs/TROUBLESHOOTING.md): fallos y diagnóstico.
- [`CHANGELOG.md`](CHANGELOG.md): 0.1 → 1.0.2.

## Desarrollo

```powershell
go vet ./...
go test ./...
go test -tags integration -v .
go build -trimpath -ldflags "-s -w" -o px1-mcp.exe .
./px1-mcp.exe -version
```

Estructura:

```
.
├── main.go
├── internal/
│   ├── config/        # px1-mcp.config.json
│   ├── gpu/           # nvidia-smi + normalización
│   ├── hotkey/        # parseo + SendInput nativo
│   ├── px1/           # user.config, proceso, integridad, versión
│   └── server/        # tools MCP
├── docs/
├── integration_test.go
└── px1-mcp.config.json
```

## Limitaciones

- Solo Windows x64.
- No crea perfiles ni curvas; eso se hace en la GUI de PX1.
- `nvidia-smi` debe estar en `PATH`.
- La verificación se basa en `power.limit`; cambios puramente de curva no son visibles.
- El `.exe` no está firmado; Windows SmartScreen puede avisar si lo descargas ya compilado.

## Licencia

Sin licencia definida todavía. Si vas a reutilizar el código, abre un issue o pide una licencia
explícita antes de distribuirlo.
