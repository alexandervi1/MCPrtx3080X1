# Solución de problemas (Go 1.0)

## Diagnóstico en 30 segundos

```powershell
cd C:\ruta\a\MCPrtx3080X1
go test -tags integration -v .
```

El test compila contra el `.exe`, lista las 6 tools, lee GPU/PX1 y hace un dry-run. No envía teclas.

## Compilación

### `go: command not found`

Instala Go 1.26+ desde https://go.dev/dl y abre una consola nueva. Comprueba:

```powershell
go version
```

### `missing go.sum entry` / errores de módulos

```powershell
go mod tidy
go mod download
```

Si estás detrás de un proxy corporativo:

```powershell
$env:GOPROXY = "https://proxy.golang.org,direct"
```

### `go build` falla con `golang.org/x/sys`

El SDK MCP exige Go 1.25 y `x/sys` 1.26. Actualiza Go; no bajes las versiones a mano.

## Registro en el agente

- Usa **rutas absolutas** en `command`, `cwd` y `env`.
- `args` debe ser `[]` (el `.exe` no recibe argumentos).
- Reinicia el agente: el servidor se lanza al inicio.
- Comprueba `omp mcp list`.
- Ejecuta el `.exe` a mano: debe imprimir `px1-mcp: config ...` y quedarse esperando por stdio.

## Precision X1

### `installed: false`

El servidor busca `C:\Program Files\EVGA\Precision X1\PrecisionX_x64.exe`. Si está en otro sitio,
ajusta `precisionX1.installDir` y `precisionX1.exe`.

### `running: false`

PX1 no está corriendo o no está en la bandeja. Ábrelo. El servidor no lo lanza por su cuenta.

### `px1_user_config: null`

No se encontró `user.config`:

```powershell
Get-ChildItem "$env:LOCALAPPDATA\EVGA_Co.,_Ltd" -Recurse -Filter user.config -Force
```

Ejecuta PX1 una vez con el mismo usuario que el agente o fija `precisionX1.userConfigPath`.

### `ready_profiles: []`

PX1 no tiene hotkeys asignados. Settings → Hotkeys → asigna `Ctrl+Alt+0…9` → OK → `px1_profiles`.
Si asignaste otras teclas, cambia el mapa o la asignación: el servidor envía lo que dice
`profileHotkeys`.

### `confirm=true` lanza "no hotkey assigned"

Preflight correcto; no se envió nada. Asigna ese slot.

## Inyección de teclas

### `SendInput inserted 0 of N events`

UIPI u otro hook bloqueó la entrada. Comprueba:

```powershell
go test -tags integration -run TestSendInputReachesHotkey -v .
```

Ese test registra `Ctrl+Alt+F12` y verifica que `SendInput` lo dispara. Si pasa, la inyección local
funciona y el problema es específico de PX1 (sin foco, hotkey no registrado, conflicto con otra app).

### `px1_elevated: true` y `px1_path` con valor

Es normal. `px1_path` se lee con `PROCESS_QUERY_LIMITED_INFORMATION`; `px1_elevated` compara el nivel
de integridad del token, que es lo que UIPI mira. No hay contradicción.

### El hotkey se envía pero no pasa nada

1. Prueba el hotkey a mano con PX1 en la bandeja.
2. Revisa conflictos con otra aplicación.
3. Verifica `px1_profiles → px1_hotkeys` para ese slot.
4. Comprueba `px1_status.running`.
5. Si a mano funciona y por MCP no, revisa el resultado de `TestSendInputReachesHotkey` y el conteo
   que devuelve `SendInput`.

### `applied: null` / `power_limit_changed: false`

Sin cambio de `power.limit` en ~1.3 s. Es lo esperado si el perfil solo toca curva/clocks/ventilador.
Revisa `px1_profiles → profiles[].power_target_pct` y valida bajo carga.

## NVIDIA

```powershell
where.exe nvidia-smi
nvidia-smi --query-gpu=name --format=csv,noheader
```

Si falla, actualiza el driver o añade su carpeta al `PATH`.

## Antivirus / SmartScreen

El `.exe` no está firmado. Si lo compilaste tú, añade una exclusión de carpeta. Si lo descargaste,
verifica el SHA-256 publicado en el release o compílalo localmente con `go build`.

## Recolectar un informe

```powershell
go version
go test -tags integration -v .
```

Adjunta la salida y `px1-mcp.config.json` sin datos personales. No adjuntes `user.config` completo.
