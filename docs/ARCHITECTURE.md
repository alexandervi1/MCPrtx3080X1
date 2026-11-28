# Arquitectura y decisiones

## 1. Problema

EVGA Precision X1 es una aplicación WPF cerrada:

- No publica API, CLI, named pipes ni socket local documentado.
- Sus perfiles (power target, offsets, curva V/F, ventilador) viven en su propio estado.
- Los perfiles se pueden aplicar desde la GUI o mediante **hotkeys globales** que el usuario asigna
  dentro de la aplicación.

Un agente MCP necesita una superficie estable y verificable. Automatizar la GUI (UI Automation,
clic en sliders, arrastre de puntos de curva) es frágil: cambios de layout, DPI, idioma o versión
rompen el flujo y pueden aplicar valores peligrosos sin que el agente lo sepa.

## 2. Alcance elegido

| Capacidad | Decisión |
|---|---|
| Leer telemetría NVIDIA | Sí, `nvidia-smi` con campos fijos. |
| Leer estado real de Precision X1 | Sí, proceso + `user.config`. |
| Aplicar un perfil guardado | Sí, hotkey global previamente asignado por el usuario. |
| Crear/editar curva V/F, voltaje o power limit | No. Solo la GUI de Precision X1. |
| Escribir `user.config` o el registro | No. PX1 es el único dueño de su estado. |
| Controlar sliders por UI Automation | No. Frágil y peligroso. |

El contrato es: **el agente puede cambiar entre estados que el usuario ya definió**, no inventar
estados nuevos.

## 3. Componentes

```mermaid
flowchart LR
  A[Agente MCP] -- stdio JSON-RPC --> B[server.js]
  B -- execFile --> C[nvidia-smi]
  B -- PowerShell fijo --> D[Get-Process / Get-Item]
  B -- lectura XML --> E[user.config de PX1]
  B -- keybd_event --> F[Precision X1]
  F -- aplica perfil --> G[GPU]
  C -- telemetría --> G
```

| Pieza | Responsabilidad |
|---|---|
| `McpServer` + `StdioServerTransport` | Protocolo MCP, registro de tools, serialización. |
| `queryGpu` | Invoca `nvidia-smi` y normaliza CSV a JSON. |
| `readPx1Settings` | Localiza y parsea `user.config` con PowerShell `[xml]`. |
| `px1Status` | Proceso, elevación, perfiles y hotkeys reales. |
| `parseHotkey` / `sendHotkey` | Validación y envío de la combinación. |
| `compactGpu` | Snapshot mínimo para verificar el efecto. |

No hay estado persistente en el servidor. Cada llamada lee el mundo real.

## 4. Secuencia de `px1_apply_profile`

```mermaid
sequenceDiagram
  participant A as Agente
  participant S as px1-mcp
  participant P as Power/shell
  participant X as Precision X1
  participant G as nvidia-smi
  A->>S: px1_apply_profile(profile=1, confirm=true)
  S->>P: Get-Process + user.config
  P-->>S: running=true, hotkey asignado=false
  alt hotkey no asignado
    S-->>A: isError "bind ctrl+alt+1 ..."
  else hotkey asignado
    S->>G: power.limit antes
    S->>X: keybd_event(Ctrl, Alt, 1)
    S->>G: power.limit a los 500 ms
    alt sin cambio
      S->>G: reintento a los 1300 ms
    end
    S-->>A: applied true/null + gpu_before/gpu_after
  end
```

El dry-run (`confirm` ausente o `false`) hace el mismo preflight pero no envía teclas.

## 5. Estado de Precision X1

### Localización

PX1 es una aplicación ClickOnce. Su configuración de usuario está en:

```
%LOCALAPPDATA%\EVGA_Co.,_Ltd\PrecisionX_x64.exe_Url_<hash>\<versión>\user.config
```

`findPx1UserConfig()` recorre los directorios `PrecisionX_x64.exe_Url_*`, busca `user.config` y elige
el de `mtime` más reciente. Se puede forzar con `precisionX1.userConfigPath`.

### Contenido relevante

- `Profile_Hotkey0` … `Profile_Hotkey9`: XML serializado. **Vacío = sin hotkey**.
- `VgaProfiles > Items > GpuProfiles*`:
  - `index` del slot (`4294967295` = `-1`, ajustes por defecto).
  - `Items > GpuProfile`: `PowerTarget`, `GpuTempTarget`, `GpuVoltageControlPercent`,
    `GpuClockOffset`, `MemoryClockOffset`, `GpuFan0SpeedAuto`, `GpuFan0Speed`.

El parseo se hace con PowerShell `[xml]` en lugar de regex: el archivo tiene 2 500+ líneas y anidación
variable. Los números se convierten con `InvariantCulture` porque el XML usa punto decimal aunque
Windows esté en configuración regional española.

`[xml]` no modifica el archivo: es lectura pura.

## 6. Inyección del hotkey

```js
parseHotkey("ctrl+alt+1")
// { modifiers: [0x11, 0x12], vk: 0x31 }
```

Reglas:

- Al menos un modificador (`ctrl`, `alt`, `shift`).
- Una única tecla: `0`–`9` (VK `0x30+n`) o `F1`–`F12` (VK `0x6F+n`).
- Duplicados de modificador se eliminan.
- Cualquier otra cosa lanza error antes de ejecutar PowerShell.

El envío usa `keybd_event` con el orden:

1. `Down` de cada modificador (20 ms entre ellos).
2. `Down` de la tecla.
3. 30 ms.
4. `Up` de la tecla.
5. `Up` de los modificadores en orden inverso.
6. 30 ms de margen.

Cada llamada compila un tipo C# pequeño con `Add-Type` en un proceso PowerShell nuevo, por lo que no
hay colisión de ensamblados entre llamadas.

## 7. Elevación, UIPI y hooks

Hechos medidos en el equipo de referencia:

- Precision X1 corre **elevado** (su `Path` no es legible desde un proceso medio).
- El servidor MCP corre con la integridad del agente (medio).
- El binario de PX1 importa `SetWindowsHookEx`, `WH_KEYBOARD_LL`, `CallNextHookEx` y
  `UnhookWindowsHookEx`: instala un hook global de teclado de bajo nivel.

Un hook `WH_KEYBOARD_LL` recibe la entrada inyectada globalmente, incluida la generada por un proceso
de integridad menor; UIPI bloquea la entrega de mensajes a ventanas de mayor integridad, no la
notificación al hook. Aun así, esto **no se asume**: `px1_apply_profile` compara el power limit antes
y después. Si no hay cambio observable, devuelve `applied: null`.

Si en el futuro una versión de PX1 deja de usar el hook y pasa a `RegisterHotKey` con filtros, el
mismo mecanismo de verificación lo delatará.

## 8. Verificación del efecto

```js
const before = await compactGpu();
await sendHotkey(hotkey);
await sleep(500);
let after = await compactGpu();
if (after.power_limit_w === before.power_limit_w) {
  await sleep(800);
  after = await compactGpu();
}
```

Por qué el power limit:

- Es un valor estable en reposo (no como clocks o potencia instantánea).
- Cambia de forma inequívoca entre un perfil de 70 % y uno de 100 %.
- Está disponible en `nvidia-smi` sin permisos especiales.

Limitación: un perfil que solo cambia la curva V/F no altera `power.limit`; en ese caso el resultado
correcto es "no observado", no un falso éxito.

## 9. Decisiones y alternativas

### ¿Por qué no UI Automation?

- Depende de nombres de controles, DPI, idioma y layout.
- Un clic mal calculado puede mover un slider de voltaje o power target a un valor no deseado.
- No hay confirmación fiable de que el valor aplicado sea el esperado.

El hotkey es una superficie pequeña y explícita que el usuario controla.

### ¿Por qué no escribir `user.config`?

- PX1 mantiene el estado en memoria y reescribe el archivo al guardar/salir; una edición externa se
  pierde o se ignora.
- El esquema de `Profile_HotkeyN` no está documentado; escribirlo a ciegas puede corromper ajustes.
- La GUI ya ofrece la asignación; una sola vez por slot.

### ¿Por qué Node y no Go?

| Criterio | Node actual | Go |
|---|---|---|
| SDK MCP | Oficial, TypeScript | SDK oficial/terceros, maduro |
| Runtime en el equipo | Ya instalado (agente MCP) | Binario único, sin runtime |
| XML de PX1 | PowerShell `[xml]` | `encoding/xml` nativo |
| Inyección Win32 | PowerShell + `keybd_event` | `syscall`/`x/sys/windows` directo |
| Coste de cambio | 0 | Reescribir y re-verificar todo |
| Distribución | `npm install` | Release `.exe` |

Una reescritura en Go tendría sentido si el objetivo fuera distribuir un `.exe` autónomo a usuarios
sin Node, o eliminar el coste de PowerShell por llamada (≈300–600 ms). Hoy no compensa: duplicaría
código ya verificado contra hardware real y no añadiría capacidad. Si se hace, debe ser una versión
2 con paridad de tools y los mismos tests de integración.

### ¿Por qué PowerShell para el XML?

- `user.config` es XML con anidación y entidades; regex es frágil.
- Evita añadir una dependencia de parser al proyecto.
- El coste (un proceso por llamada) es aceptable para tools de diagnóstico.
- `[xml]` está disponible en cualquier Windows soportado.

## 10. Límites conocidos

- Solo Windows x64.
- `nvidia-smi` debe estar en `PATH`.
- La detección de hotkeys depende del perfil de Windows que ejecutó PX1.
- Los hotkeys se leen como "asignado / no asignado"; el XML interno no se compara con el mapa del MCP.
  Por eso la configuración debe usar exactamente las combinaciones asignadas en PX1.
- No hay autenticación ni red: el transporte es stdio y el servidor no abre puertos.
