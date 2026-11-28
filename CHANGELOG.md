# Changelog

Formato basado en [Keep a Changelog](https://keepachangelog.com/es-ES/1.1.0/).
Versionado semántico.

## [1.0.3] - 2026-11-28

### Añadido

- Soporte de teclas de teclado numérico: `numpad0`–`numpad9` y alias `num0`–`num9` (VK `0x60`–`0x69`).
- El `px1-mcp.config.json` incluido mapea el slot 0 a `ctrl+alt+numpad0`, que es lo que PX1 captura
  al pulsar el 0 del teclado numérico.

### Añadido en tests

- Parseo de `numpad0`, `numpad9`, `num5` y rechazo de `numpad10`.

## [1.0.2] - 2026-11-28

### Corregido

- `px1_apply_profile` expone `preflight.px1_user_config_error`; con un `user.config` ilegible,
  `confirm=true` falla con `cannot verify ...` en vez de "no hotkey assigned".
- README/TOOLS distinguen autodetección sin archivo (sin error, `ready:true`) de una ruta forzada
  ilegible (error, `ready:false`).
- El ejemplo de `px1_status` en TOOLS ya no mezcla un error con `hotkeys_ready:false` ni lista slots
  que no están en `profile_hotkeys`.
- Documentados `window_title`/`window_handle` y el comportamiento sin ventana.
- ARCHITECTURE ya no dice que el proceso se compara con el literal `PrecisionX_x64.exe`.
- `max_limit_w` pasa por `numericOrNil`, igual que los otros límites.

### Añadido

- Tests para los dos casos de `user.config` ausente: autodetección y ruta forzada ilegible.
- Cobertura del preflight de `px1_apply_profile` con error de configuración.

## [1.0.1] - 2026-11-28

### Corregido

- `gpu_throttle.active_bitmask` vuelve a ser numérico (`0x…0001` → `1`) en vez de string.
- `power.limit_w` / `default_limit_w` devuelven `null` si no son numéricos, como en 0.2.
- `[N/A]` ya no se reporta como motivo de throttling activo.
- Sin `user.config`, `ready_profiles` y `missing_hotkeys` quedan vacíos y `hotkeys_ready` es `null`;
  antes se listaban los 10 slots como faltantes.
- `px1_user_config_error` expone por qué no se pudo leer `user.config`.
- El proceso se busca por el nombre configurado en `precisionX1.exe`, no por un literal.
- El checksum se publica con LF, compatible con `sha256sum -c` en Linux.

### Añadido

- `TestSendInputReachesLowLevelHook`: valida la secuencia completa (Ctrl, Alt, F12 ↓/↑) contra un hook
  `WH_KEYBOARD_LL`, el mismo mecanismo que usa Precision X1.
- `docs/TOOLS.md`: contratos JSON completos de las seis tools.
- Tests de `[N/A]`, límites nulos, readiness sin `user.config` y archivo malformado.

### Cambiado

- Eliminado el campo muerto `hotkey.Combo.Original`.

## [1.0.0] - 2026-11-28

### Cambiado (reescritura completa)

- Servidor reimplementado en **Go 1.26**; el runtime ya no necesita Node.js ni PowerShell.
- Un único `px1-mcp.exe` (~9 MB con `-ldflags "-s -w"`).
- Telemetría con `nvidia-smi` y parseo CSV nativo.
- `user.config` de Precision X1 parseado con `encoding/xml` (perfiles y hotkeys reales).
- Proceso, ruta, versión y ventana con APIs Win32 (Toolhelp32, `version.dll`, `EnumWindows`).
- `px1_elevated` ahora compara el **nivel de integridad del token**, no la legibilidad de la ruta.
- Inyección del hotkey con `SendInput` en una sola llamada atómica; error explícito si UIPI bloquea.
- Se mantienen las 6 tools, el preflight y la verificación de `power.limit`.

### Añadido

- Suite unitaria (`go test ./...`) y de integración (`go test -tags integration -v .`).
- `TestSendInputReachesHotkey`: registra `Ctrl+Alt+F12` y verifica la inyección real.
- Métricas nativas de readiness por slot (`ready_profiles`, `missing_hotkeys`).
- Workflow de release por tag `v*`: tests, `.exe`, SHA-256 y assets publicados.
- `px1-mcp.exe -version` para verificar el binario.

### Eliminado

- `server.js`, `test-client.mjs`, `package.json`, `package-lock.json` y `node_modules`.
- Dependencia de PowerShell para XML, procesos, versión e inyección.

### Verificado

- `go vet ./...`, `go test ./...`.
- `go test -tags integration -v .` contra RTX 3080 + Precision X1 1.3.7.0 en Windows 11.
- Preflight con `confirm=true` sin hotkey: error, sin inyección.
- `SendInput` dispara un hotkey global registrado por el propio test.

## [0.2.0] - 2026-11-28

### Añadido

- Tool `px1_profiles`: lee los perfiles y los hotkeys reales desde el `user.config` de Precision X1.
- `px1_status` incluye `px1_hotkeys`, `px1_hotkey_details`, `px1_user_config`, `px1_profiles`,
  `px1_elevated`, `server_elevated`, `ready_profiles` y `missing_hotkeys`.
- `px1_apply_profile` con preflight: rechaza `confirm=true` si Precision X1 no tiene el hotkey de ese
  slot asignado.
- `px1_apply_profile` verifica el efecto comparando `power.limit` antes/después (con reintento) y
  devuelve `applied: null` si no hay cambio observable.
- `precisionX1.userConfigPath` para forzar la ruta de `user.config`.
- Documentación: `docs/ARCHITECTURE.md`, `docs/TROUBLESHOOTING.md`, README ampliado, CHANGELOG.
- `.gitignore`, `engines.node`, script `check`, metadatos de repositorio.

### Cambiado

- `px1_hotkeys` compara el mapa del MCP con el de Precision X1 en lugar de repetir la configuración.
- Los números del XML se parsean con `InvariantCulture` (evita fallos con configuración regional
  española).
- `px1_status` y `px1_profiles` distinguen "todos los slots listos" (`hotkeys_ready`) de "slots
  concretos listos" (`ready_profiles`).

### Corregido

- `px1_apply_profile` devolvía `applied: true` aunque Precision X1 no tuviera ningún hotkey asignado.
- Codificación de salida y rutas con espacios en los scripts de PowerShell.

### Verificado

- `node --check server.js`.
- `node test-client.mjs` contra Precision X1 1.3.7.0 + RTX 3080 en Windows 11.
- Preflight con `confirm=true` sin hotkey: devuelve `isError` y no envía teclas.

## [0.1.0] - 2026-11-27

### Añadido

- Servidor MCP stdio con `gpu_status`, `gpu_throttle`, `px1_status`, `px1_hotkeys` y
  `px1_apply_profile`.
- Lectura de telemetría con `nvidia-smi`.
- Envío de hotkeys de perfil con `keybd_event` vía PowerShell.
- Dry-run por defecto en `px1_apply_profile`.
