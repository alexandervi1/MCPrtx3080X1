# Changelog

Formato basado en [Keep a Changelog](https://keepachangelog.com/es-ES/1.1.0/).
Versionado semántico.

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
