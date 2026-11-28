# Solución de problemas

## Diagnóstico en 30 segundos

```powershell
cd C:\ruta\a\MCPrtx3080X1
node test-client.mjs
```

La salida responde a casi todo:

| Bloque | Qué mirar |
|---|---|
| `px1_status` | `installed`, `running`, `px1_user_config`, `ready_profiles`. |
| `px1_profiles` | Perfiles guardados y `missing_hotkeys`. |
| `px1_hotkeys` | Comparación `mcp_hotkeys` ↔ `px1_hotkeys`. |
| `px1_apply_profile` | `ready`, `preflight.px1_hotkey_assigned`. |
| `gpu_status` | `power.limit_w` y `limit_pct_of_default`. |

## Casos

### `px1_status.installed: false`

El servidor busca `C:\Program Files\EVGA\Precision X1\PrecisionX_x64.exe`.

1. Comprueba la ruta real:
   ```powershell
   Get-ChildItem "C:\Program Files\EVGA\Precision X1" -Filter PrecisionX_x64.exe
   ```
2. Si está en otro sitio, edita `precisionX1.installDir` y `precisionX1.exe` en
   `px1-mcp.config.json`.

### `px1_status.running: false`

Precision X1 no está corriendo. Ábrelo y déjalo minimizado en la bandeja. El servidor no lo lanza por
su cuenta: aplicaría perfiles a ciegas si lo hiciera.

### `px1_user_config: null`

No se encontró `user.config`.

1. Abre Precision X1 al menos una vez con el mismo usuario de Windows que ejecuta el agente.
2. Verifica:
   ```powershell
   Get-ChildItem "$env:LOCALAPPDATA\EVGA_Co.,_Ltd" -Recurse -Filter user.config -Force
   ```
3. Si la ruta es distinta, fija `precisionX1.userConfigPath` con la ruta absoluta.

### `ready_profiles: []` o `missing_hotkeys` con todos los slots

Precision X1 no tiene hotkeys asignados. `Profile_HotkeyN` está vacío.

1. Precision X1 → **Settings → Hotkeys**.
2. Asigna `Ctrl+Alt+0` al slot 0, `Ctrl+Alt+1` al slot 1, etc. (los del mapa).
3. Pulsa **OK**.
4. Vuelve a ejecutar `px1_profiles`.

Si asignaste un hotkey distinto al del mapa, o cambias el mapa o cambias la asignación: el servidor
envía lo que dice `profileHotkeys`, no lo que PX1 tenga guardado.

### `px1_apply_profile(confirm=true)` lanza "no hotkey assigned"

Es el preflight funcionando. No se envió ninguna tecla. Asigna ese slot en PX1 o usa otro perfil.

### El hotkey se envía pero no pasa nada

1. Comprueba el mapping real:
   ```
   px1_profiles → px1_hotkeys / ready_profiles
   ```
2. Comprueba que Precision X1 sigue corriendo:
   ```
   px1_status → running, pid
   ```
3. Prueba el hotkey a mano (con PX1 en la bandeja): si a mano tampoco cambia el perfil, el problema
   está en PX1 o en el conflicto con otra aplicación, no en el MCP.
4. Comprueba conflictos: otra app puede haber registrado la misma combinación. Cambia el hotkey en
   PX1 y en `px1-mcp.config.json`.
5. Si a mano funciona pero por MCP no, revisa `px1_elevated` y `server_elevated` en `px1_status`. El
   servidor no requiere elevación, pero si tu PX1 usa `RegisterHotKey` en lugar del hook global,
   puede filtrar entrada inyectada. La comparación de `power.limit` lo detectará como
   `applied: null`.

### `applied: null` / `power_limit_changed: false`

El hotkey se envió, pero `power.limit` no cambió en ~1.3 s.

- Es lo esperado si el perfil solo altera la curva V/F, clocks o ventilador.
- Si esperabas un cambio de power target, revisa que el slot tenga realmente ese valor:
  ```
  px1_profiles → profiles[].power_target_pct
  ```
- Verifica bajo carga: en reposo muchos perfiles no son visibles por límite de potencia.

### `nvidia-smi` no encontrado

```powershell
where.exe nvidia-smi
nvidia-smi --query-gpu=name --format=csv,noheader
```

Si falla, reinstala/actualiza el driver NVIDIA o añade la carpeta del driver al `PATH`. El servidor
no necesita admin para leer telemetría.

### Error de PowerShell / `Add-Type`

Síntomas: `px1_status` funciona pero `px1_apply_profile` falla con un error de compilación.

1. Comprueba el modo de lenguaje:
   ```powershell
   $ExecutionContext.SessionState.LanguageMode
   ```
   Debe ser `FullLanguage`. `ConstrainedLanguage` (WDAC/AppLocker) bloquea `Add-Type`.
2. Algunos antivirus bloquean la compilación dinámica. Añade una exclusión para el proceso
   `powershell.exe` o ejecuta el agente sin esa política.
3. El servidor ya invoca PowerShell con `-NoProfile -NonInteractive -ExecutionPolicy Bypass`; no
   necesita cambiar la política global.

### El servidor no aparece en el agente

1. Valida el JSON de `~/.omp/agent/mcp.json` (comillas, barras dobles).
2. Usa rutas absolutas en `command`, `args` y `cwd`.
3. Reinicia el agente; el proceso MCP se carga al inicio.
4. Comprueba:
   ```powershell
   omp mcp list
   ```
5. Arranca el servidor a mano para ver errores de importación:
   ```powershell
   node server.js
   ```
   Debe imprimir `px1-mcp: config ...` y quedarse esperando por stdio (Ctrl+C para salir).

### Funciona en una terminal pero no dentro del agente

El agente puede ejecutarse con otro usuario, otra integridad o otro `PATH`.

- Comprueba `px1_status.px1_user_config`: si es `null`, ese usuario no tiene el `user.config`.
- Comprueba que `nvidia-smi` esté en el `PATH` **de ese proceso**.
- No ejecutes el agente como administrador salvo necesidad: cambia la integridad y puede alterar la
  entrega de entrada.

## Comprobar que el servidor envía la combinación correcta

Puedes registrar un hotkey de prueba no usado por PX1 (`Ctrl+Alt+F12`) en una consola PowerShell y
luego enviarlo desde otro proceso. Si el listener lo recibe, la inyección funciona.

```powershell
Add-Type @"
using System;
using System.Runtime.InteropServices;
public class HK {
  [DllImport("user32.dll")] public static extern bool RegisterHotKey(IntPtr hWnd, int id, uint mods, uint vk);
  [DllImport("user32.dll")] public static extern bool UnregisterHotKey(IntPtr hWnd, int id);
  [DllImport("user32.dll")] public static extern int GetMessage(out MSG msg, IntPtr hWnd, uint min, uint max);
  public struct MSG { public IntPtr hwnd; public uint message; public IntPtr wParam; public IntPtr lParam; public uint time; public int x; public int y; }
}
"@
[void][HK]::RegisterHotKey([IntPtr]::Zero, 1, 0x3, 0x7B)  # Ctrl+Alt+F12
$msg = New-Object HK+MSG
while ([HK]::GetMessage([ref]$msg, [IntPtr]::Zero, 0, 0) -ne 0) {
  if ($msg.message -eq 0x0312) { "HOTKEY OK"; break }
}
[void][HK]::UnregisterHotKey([IntPtr]::Zero, 1)
```

Limitación: ese listener corre con tu integridad, así que prueba la inyección pero no la entrega a un
proceso elevado. La prueba definitiva con PX1 es manual (hotkey a mano) más la comparación de
`power.limit` que hace el servidor.

## Recolectar un informe

Adjunta a un issue:

```powershell
node --version
node test-client.mjs
```

y el contenido de `px1-mcp.config.json` **sin** datos personales. No adjuntes `user.config` completo:
contiene ajustes del sistema y perfiles.
