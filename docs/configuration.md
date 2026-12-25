# Configuración

## `config.json`

Se genera al lado del ejecutable la primera vez. Casi todo se puede cambiar también desde Ajustes en el panel, y se aplica la próxima vez que inicies cada servidor. Como guarda claves, solo lo pueden abrir la cuenta que corre el programa y los administradores del equipo.

| Campo | Qué hace |
|---|---|
| `java_path` | Java que se usa si una instancia no tiene uno propio. `"java"` usa el que esté en el `PATH`. |
| `jar_name` | Nombre del jar del servidor dentro de cada instancia. Por defecto `server.jar`. |
| `ram_gb` | RAM para instancias nuevas, en GB. Por defecto 4. |
| `playit_path` | Dónde está, o se va a descargar, Playit. |
| `ngrok_path` | Dónde está, o se va a descargar, ngrok. |
| `ngrok_authtoken` | Token de tu cuenta de ngrok. Sin él, ninguna instancia puede usar ngrok. |
| `backups_path` | Carpeta de los backups. Vacío usa `backups/`, al lado del programa. |
| `cloudflare_token` | Token de Cloudflare, para que el panel mantenga los registros de tu [dominio](own-domain.md). |
| `curseforge_api_key` | Tu clave de la API de CurseForge, para buscar mods ahí. Es personal: no la compartas. |
| `disabled_integrations` | Integraciones con plugins desactivadas: `chunky`, `luckperms`, `spark`, `bluemap`, `voicechat` o `plasmovoice`. |
| `disable_update_check` | `true` para no buscar versiones nuevas del programa. |
| `language` | Idioma del programa: `es` o `en`. Vacío sigue el del sistema, o inglés si no es ninguno de los dos. |

El idioma del panel va aparte, en Ajustes → Apariencia. En Linux y macOS el idioma del sistema sale de `LANGUAGE`, `LC_ALL`, `LC_MESSAGES` o `LANG`.

## Archivos que crea el programa

Al lado del ejecutable:

| Archivo | Qué guarda |
|---|---|
| `instances/` | Una carpeta por servidor. |
| `runtimes/` | Los Java descargados. |
| `backups/` | Los backups, en una carpeta por instancia. |
| `restic.exe` o `restic` | El programa que los guarda, descargado al hacer el primero. |
| `textures/` | Los bloques de Minecraft para el fondo del panel. |
| `panel_users.json`, `panel_sessions.json` | Cuentas con su apariencia, roles y sesiones del panel. Incluye las claves de la verificación en dos pasos: no los compartas. |
| `playit.log`, `playit_registry.json` | Registro de Playit e instancias que lo están usando. |

Dentro de cada instancia, además de los archivos de Minecraft:

| Archivo | Qué guarda |
|---|---|
| `instance.json` | Loader, versiones, RAM, Java y túnel. Pisa lo de `config.json`. El puerto va en `server.properties`. |
| `msm_tasks.json` | Las tareas programadas y cuántas copias automáticas se conservan. No va en los backups. |
| `instance.lock` | Quién está usando la instancia. |
| `mods_whitelist.txt`, `mods_blacklist.txt` | Mods que nunca, o siempre, se desactivan. Ver [Mods de cliente](automation.md#mods-de-cliente). |
| `msm_mods.json` | Mods con los que el servidor llegó a encender. |
| `msm_mod_origins.json` | De dónde salió cada mod instalado desde el buscador, y qué versión. |
| `msm_plugins.json` | De dónde salió cada plugin instalado desde el buscador. |
| `msm_crash.json` | La última caída, para el aviso del panel. |
| `ngrok.log` | Registro de ngrok, con la URL pública. |
