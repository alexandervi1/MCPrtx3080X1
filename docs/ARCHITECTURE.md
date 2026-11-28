# Arquitectura y decisiones (Go 1.0)

## 1. Problema

EVGA Precision X1 es una aplicación WPF cerrada: sin API, CLI ni IPC documentado. Sus perfiles viven
en su estado interno y se aplican desde la GUI o con **hotkeys globales** que el usuario asigna.

Automatizar la GUI es frágil (layout, DPI, idioma, versión) y puede mover un slider de voltaje sin
confirmación. El contrato de este servidor es más estrecho y verificable: **cambiar entre estados que
el usuario ya definió**, no inventar estados nuevos.

## 2. Alcance

| Capacidad | Decisión |
|---|---|
| Telemetría NVIDIA | `nvidia-smi`, campos fijos. |
| Estado de PX1 | Proceso + `user.config` (lectura). |
| Aplicar perfil guardado | Hotkey asignado por el usuario, vía `SendInput`. |
| Crear/editar curva o voltaje | No. Solo la GUI. |
| Escribir `user.config`/registro | No. |
| UI Automation | No. |

## 3. Componentes

```mermaid
flowchart LR
  A[Agente MCP] -- stdio JSON-RPC --> B[px1-mcp.exe]
  B -- exec.Command --> C[nvidia-smi]
  B -- Toolhelp32 + token --> D[Precision X1 process]
  B -- encoding/xml --> E[user.config]
  B -- SendInput --> F[Precision X1]
  F -- aplica perfil --> G[GPU]
  C -- telemetría --> G
```

| Paquete | Responsabilidad |
|---|---|
| `internal/server` | Tools MCP, preflight, verificación, JSON. |
| `internal/gpu` | `nvidia-smi`, CSV, normalización, snapshots. |
| `internal/px1` | `user.config`, proceso, integridad, versión, ventana. |
| `internal/hotkey` | Parseo y `SendInput`. |
| `internal/config` | JSON con defaults y merge. |

No hay estado persistente: cada llamada lee el mundo real.

## 4. `px1_apply_profile`

```mermaid
sequenceDiagram
  participant A as Agente
  participant S as px1-mcp
  participant X as Precision X1
  participant G as nvidia-smi
  A->>S: apply(profile=1, confirm=true)
  S->>S: proceso + user.config
  alt sin hotkey en PX1
    S-->>A: isError "bind ctrl+alt+1"
  else hotkey asignado
    S->>G: power.limit antes
    S->>X: SendInput(Ctrl, Alt, 1)
    S->>G: power.limit a 500 ms
    opt sin cambio
      S->>G: reintento a 1300 ms
    end
    S-->>A: applied true/null + before/after
  end
```

El dry-run ejecuta el preflight y no llama a `SendInput`.

## 5. Lectura de Precision X1

### Ruta

PX1 es ClickOnce:

```
%LOCALAPPDATA%\EVGA_Co.,_Ltd\PrecisionX_x64.exe_Url_<hash>\<versión>\user.config
```

`FindUserConfig` recorre los directorios `PrecisionX_x64.exe_Url_*`, elige el `user.config` con
`mtime` más reciente y permite forzar la ruta con `precisionX1.userConfigPath`.

### Esquema relevante

- `Profile_Hotkey0`…`Profile_Hotkey9`: XML serializado; vacío = sin hotkey.
- `VgaProfiles > Items > GpuProfiles*`:
  - `index` del slot (`4294967295` = `-1`, ajustes por defecto).
  - `Items > GpuProfile`: `PowerTarget`, `GpuTempTarget`, `GpuVoltageControlPercent`,
    `GpuClockOffset`, `MemoryClockOffset`, `GpuFan0SpeedAuto`, `GpuFan0Speed`.

Se parsea con `encoding/xml` y structs anidados (`VgaProfiles>Items>GpuProfiles`), sin regex. Los
números se convierten con `strconv.ParseFloat`, independiente de la configuración regional.

## 6. Proceso, versión e integridad (Win32 nativo)

- **Proceso**: `CreateToolhelp32Snapshot` + `Process32First/Next`, comparando el nombre de imagen
  configurado (`filepath.Base(precisionX1.exe)`; por defecto `PrecisionX_x64.exe`).
- **Ruta**: `OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION)` + `QueryFullProcessImageNameW`.
- **Ventana**: `EnumWindows` + `GetWindowThreadProcessId`, prefiriendo una ventana visible con título.
- **Versión**: `version.dll` (`GetFileVersionInfoSizeW`, `GetFileVersionInfoW`, `VerQueryValueW`).
- **Integridad**: `OpenProcessToken(TOKEN_QUERY)` + `GetTokenInformation(TokenIntegrityLevel)`.
  `px1_elevated` es `true` solo si el RID de PX1 es mayor que el del servidor. Es la barrera que
  importa para UIPI, no si la ruta es legible.

Hallazgo del port: la versión Node infería "elevado" cuando `Process.Path` fallaba. Eso daba un
falso positivo en algunos casos. La comparación de integridad es la medición correcta.

## 7. Inyección del hotkey

`parseHotkey` valida:

- al menos un modificador (`ctrl`/`control`, `alt`, `shift`);
- exactamente una tecla `0-9` (VK `0x30+n`) o `F1-F12` (VK `0x6F+n`);
- sin duplicados de modificador.

`Send` construye un `INPUT[]` de 40 bytes por evento (layout Win64) y llama a `SendInput` **una vez**:

1. modificadores abajo,
2. tecla abajo,
3. tecla arriba,
4. modificadores arriba (orden inverso).

Una sola llamada evita carreras entre eventos. Si `SendInput` inserta menos eventos de los pedidos,
se devuelve error con el conteo (UIPI u otro hook).

## 8. Verificación del efecto

```go
before, _ := gpu.ReadSnapshot(ctx)
_ = hotkey.Send(combo)
time.Sleep(500 * time.Millisecond)
after, _ := gpu.ReadSnapshot(ctx)
if gpu.SameLimit(before.PowerLimitW, after.PowerLimitW) {
    time.Sleep(800 * time.Millisecond)
    after, _ = gpu.ReadSnapshot(ctx)
}
```

Se compara `power.limit` porque es estable en reposo, cambia de forma inequívoca entre 70 % y 100 % y
está disponible sin permisos especiales. Un perfil que solo toca la curva no cambia el límite: el
resultado correcto es `applied: null`.

## 9. Decisiones

### ¿Por qué Go?

| Criterio | Node 0.2 | Go 1.0 |
|---|---|---|
| Runtime | Node 20+ | `.exe` único |
| XML | PowerShell `[xml]` | `encoding/xml` |
| Proceso/integridad | PowerShell | Win32 directo |
| Inyección | PowerShell + `keybd_event` | `SendInput` |
| Latencia por tool | 300–600 ms de shell | microsegundos + `nvidia-smi` |
| Distribución | `npm install` | copiar `.exe` |

La reescritura elimina dos dependencias de ejecución (Node y PowerShell) y permite medir integridad
de forma fiable. El coste fue reimplementar y re-verificar; la suite y el test de integración cubren
la paridad.

### ¿Por qué no escribir `user.config`?

PX1 mantiene el estado en memoria y lo reescribe; una edición externa se pierde. El esquema de
`Profile_HotkeyN` no está documentado. La GUI ya ofrece la asignación, una vez por slot.

### ¿Por qué no UI Automation?

Un clic mal calculado puede mover voltaje o power target. El hotkey es una superficie pequeña y
explícita que el usuario controla.

## 10. Límites

- Solo Windows x64; `nvidia-smi` en `PATH`.
- El binario no está firmado.
- La detección de hotkeys depende del perfil de Windows que ejecutó PX1.
- `user.config` se lee como "asignado / no asignado"; no se compara el XML con el mapa del MCP.
- Sin red ni autenticación: transporte stdio, sin puertos.
