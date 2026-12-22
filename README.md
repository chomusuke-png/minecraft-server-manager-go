# Block Machine

[![CI](https://github.com/chomusuke-png/BlockMachineSM/actions/workflows/ci.yml/badge.svg)](https://github.com/chomusuke-png/BlockMachineSM/actions/workflows/ci.yml)

Herramienta de línea de comandos (Windows y Linux) que administra servidores de Minecraft: crea instancias, descarga automáticamente el loader que elijas (Paper, Fabric, Quilt, Forge, NeoForge, Arclight o Vanilla), resuelve el Java correcto para cada versión, reinicia el servidor si se cae, y puede exponerlo a internet con un túnel ([Playit.gg](https://playit.gg) o [ngrok](https://ngrok.com), a elección por instancia) sin que tengas que abrir puertos en tu router.

Además del menú de consola trae un **panel web** (`msm serve`) para manejar todos tus servidores desde el navegador, también desde otro dispositivo: crearlos, instalarlos, arrancarlos, ver su consola en vivo y mandarles comandos.

El ejecutable y los comandos se siguen llamando `msm`, de cuando el programa era Minecraft Server Manager.

Todo está en español e inglés y, por defecto, en el idioma del sistema (inglés si no es ninguno de los dos). En el panel se fija otro en Ajustes → Apariencia; en el menú de consola, con `"language"` en `config.json` o en Ajustes del panel.

No hace falta tener Go instalado para usarla — descarga el ejecutable ya compilado para Windows o Linux.

## Descarga

Ve a la sección [Releases](../../releases) de este repositorio y descarga el binario de tu plataforma (`.exe` en Windows, sin extensión en Linux) de la última versión. Pon ese archivo solo, en una carpeta vacía dedicada (el programa va a crear ahí mismo `config.json`, `instances/` y `runtimes/` — conviene que no comparta carpeta con otra cosa).

## Requisitos

- Windows o Linux (amd64/arm64). El resto de la administración del servidor (arrancar, mods, EULA) es igual en los dos; lo único que cambia por SO es cómo se maneja el proceso del túnel por debajo.
- Conexión a internet la primera vez que crees o actualices una instancia (para descargar el jar del servidor y, si hace falta, un runtime de Java).
- Java **no es obligatorio tenerlo instalado de antemano**: si no hay uno compatible, el programa te ofrece descargar automáticamente el JDK correcto para esa versión de Minecraft (Windows y Linux, amd64/arm64).
- El túnel es opcional y se elige por instancia (Playit, ngrok o ninguno), solo si quieres exponer el server a internet sin abrir puertos en tu router:
  - **[Playit](https://playit.gg/download)** (recomendado): el programa te ofrece descargarlo solo (`playit.exe` en Windows, binario `playit` en Linux). No necesita cuenta pre-configurada — al arrancar por primera vez te muestra un link para vincularlo a tu cuenta. En Linux no abre una ventana propia como en Windows: su salida sale en la misma consola del servidor, filtrada para no taparla — sólo aparecen el link de vinculación (una vez), la confirmación de que quedó vinculado, cuántos túneles hay activos cuando cambia, y los errores. La salida completa queda en `playit.log`, en la carpeta del programa y sin los códigos de color. Si el link de vinculación se te fue de pantalla, puedes sacarlo de ahí con `grep -o 'https://playit.gg/claim/[^ ]*' playit.log | tail -1`.
  - **[ngrok](https://ngrok.com/download)**: a diferencia de Playit, siempre necesita una cuenta y un token — sácalo de [dashboard.ngrok.com/get-started/your-authtoken](https://dashboard.ngrok.com/get-started/your-authtoken) y ponlo en `ngrok_authtoken` dentro de `config.json` antes de usarlo. Cada instancia que lo use lanza su propio proceso (a diferencia de Playit, que comparte uno solo); la URL pública queda en `ngrok.log` dentro de la instancia y también se imprime en consola al arrancar.

## Primer uso

1. Ejecuta el `.exe`. La primera vez se crea un `config.json` con valores por defecto (más abajo se explica qué es cada campo).
2. Vas a ver el selector de instancias. Como todavía no hay ninguna, elige `C` para crear una.
3. Te va a pedir:
   - **Nombre** de la instancia (sin espacios, se usa como nombre de carpeta).
   - **RAM** asignada en GB. Como en todas las preguntas, Enter acepta el valor por defecto, que se muestra entre corchetes junto a su origen: acá `[por defecto: 4]`, que sale de `config.json`, y al actualizar una instancia `[actual: 6]`. En los menús, la opción que toma Enter se marca al final de su línea (`— recomendado`, `— actual`) y la pregunta dice qué hace Enter.
   - **Túnel**: Playit (recomendado y por defecto), ngrok o ninguno.
4. Como todavía no tiene el jar del servidor, te pregunta si quieres descargarlo automáticamente. Si dices que sí:
   - Tipo de servidor, que define qué puedes instalarle: **Paper** acepta plugins; **Fabric**, **Quilt**, **Forge** y **NeoForge** aceptan mods (Quilt también carga los de Fabric); **Arclight** acepta plugins y mods; y **Vanilla** no acepta ni plugins ni mods. El menú muestra esto al lado de cada opción.
   - Versión de Minecraft: se consulta cuáles soporta el tipo de servidor que elegiste y la pregunta muestra el rango, por ejemplo `Versión de Minecraft para Arclight (1.16.5 a 1.21.11) [1.21.11]`. Enter toma la más reciente, o escribes la que quieras, incluidas las `-rc`, `-pre` o snapshots que ese loader publique. Si escribes una que no soporta, te lo dice en el momento y te sugiere las más cercanas (ej. para `1.20.3` en Arclight: `1.20.4, 1.20.2, 1.20.1`). Se aceptan tanto la numeración clásica (`1.X`) como la numeración por año que Minecraft usa desde la `26.1`. Si la API del loader no responde, se pide escrita a mano sin validar.
   - Versión del loader: se consulta qué hay publicado para esa versión de Minecraft y puedes elegir la **más reciente**, la **estable** o escribir una en particular. Vanilla no pregunta nada porque no tiene versión propia. Qué significa cada opción según el loader: en Paper es el número de build (estable = canal `default`), en Fabric la versión del loader (el instalador siempre es el estable), en Quilt la versión del loader entre las compatibles con esa versión de Minecraft (estable = sin `-beta`/`-pre`), en Forge lo que publica como `latest` y `recommended`, en NeoForge la última del maven contra la última sin `-beta`/`-alpha`, y en Arclight la build más reciente (que suele ser una snapshot) contra la última del canal estable. Si el loader no publicó ninguna estable para esa versión, esa opción no aparece; pasa hoy con NeoForge en la `26.1` y la `26.3`, que sólo tienen betas.
   - Arclight (plugins de Bukkit sobre un servidor con mods) corre sobre Forge, NeoForge o Fabric según la versión de Minecraft. Si hay más de una base, primero te pregunta cuál y después la versión; la versión se guarda con la base adelante (ej. `neoforge-1.0.1-8ec9529`). El primer arranque tarda más porque Arclight descarga las librerías del loader. Arclight no corre en Java más nuevos que 22, así que si tu Java del sistema es más nuevo te ofrece conseguir uno compatible.
   - Si el Java que tienes no es compatible con esa versión, te ofrece conseguir uno (descarga automática de [Adoptium](https://adoptium.net/) o indicar la ruta a un Java que ya tengas instalado). Si la descarga falla, por ejemplo sin internet, vuelve a ese menú para que puedas reintentar o indicar la ruta. Qué Java pide cada versión se lo pregunta a Mojang al instalar y lo guarda en `instance.json` como `java_major`, así que funciona también con versiones nuevas; sin conexión usa una tabla interna.
5. Configuras `server.properties` la primera vez: MOTD, dificultad, tipo de mundo (normal, plano, biomas grandes o amplificado), jugadores máximos, `online-mode` y **puerto**. Todo con Enter para aceptar el valor por defecto que se muestra entre corchetes.
6. Si la instancia usa un túnel (o aceptaste descargarlo), se lanza. Con Playit, en Windows en su propia ventana y en Linux en la misma consola (logueado en `playit.log`). Con ngrok, la URL pública se imprime en consola y queda en `ngrok.log` dentro de la instancia.
7. Aceptas el EULA de Mojang (obligatorio para que el servidor arranque).
8. El servidor arranca. Puedes escribir comandos de consola de Minecraft directamente en esa misma terminal (`stop`, `say hola`, etc.) — se reenvían al proceso del servidor. `Ctrl+C` hace un apagado prolijo (guarda el mundo antes de cerrar).

## El menú principal

```
==========================================================================================
  BLOCK MACHINE                                                                     v1.4.0
  por chomusuke-png (Zumito)
==========================================================================================

  INSTANCIAS
       NOMBRE             MINECRAFT  LOADER    VERSION   RAM  PUERTO  TUNEL
    1) mi_server          1.20.1     paper     133       4GB  25565   playit
    2) survival-hardcore  1.21.1     fabric    0.19.3    6GB  25570   ngrok
    3) puro-vanilla       1.21.8     vanilla   -         4GB  25580   playit

  ACCIONES
    C) crear nueva instancia
    U) actualizar loader de una instancia
    D) borrar una instancia
    Q) salir
```

- Un número selecciona esa instancia y la arranca.
- `C` crea una instancia nueva.
- `U` te deja elegir una instancia existente y cambiarle el tipo de loader, la versión de Minecraft, la versión del loader, la RAM, el puerto y el túnel, sin tener que borrarla y crearla de nuevo. Primero eliges el loader y después escribes la versión de Minecraft, validada contra las que ese loader soporta: Enter mantiene la actual, siempre que el loader la soporte. Si no la soporta, Enter no elige nada y tienes que escribir otra a propósito, para no cambiar la versión del mundo por accidente. En el menú de versión del loader aparece primero `Mantener la actual`, que es lo que toma si presionas Enter; sólo se ofrece si no cambiaste ni el loader ni la versión de Minecraft, porque en ese caso la versión vieja ya no aplica.
- `D` te deja elegir una instancia y borrarla por completo (mundo, mods, configuración, todo). Pide escribir el nombre exacto para confirmar; cualquier otra cosa (o Enter en blanco) cancela sin tocar nada.
- `Q` sale del programa.

## El panel web

```bash
# Windows
.\msm-windows-amd64.exe serve

# Linux
./msm-linux-amd64 serve
```

Abre `http://127.0.0.1:8080` en el navegador. El panel deja corriendo los servidores que inicies desde él mientras siga abierto; `Ctrl+C` en esa consola los detiene a todos guardando los mundos antes de cerrarse. El menú de siempre sigue disponible ejecutando el programa sin `serve`, y los dos pueden estar abiertos a la vez: lo que no se puede es usar la misma instancia desde los dos. Quien la abre primero deja un `instance.lock` en su carpeta y el otro avisa que está en uso en vez de arrancar un segundo servidor sobre el mismo mundo. Si el programa que la tenía se cerró de golpe (un corte de luz, por ejemplo), el bloqueo se ignora solo.

### Primera vez

La primera vez que lo abres no hay ninguna cuenta. La consola donde corre `msm serve` muestra un código de un solo uso:

```
[*] Todavía no hay administrador. Ábrelo en el navegador y usa este código para crearlo: 42fa59c56e24
```

En el navegador te pide ese código, un usuario y una contraseña de al menos 8 caracteres. El código existe para que nadie más pueda quedarse con el panel si lo abriste a la red antes de crear la cuenta: solo lo ve quien tiene acceso a la consola. Esa primera cuenta es la del administrador. Las cuentas se guardan en `panel_users.json`, al lado del ejecutable, con las contraseñas cifradas con bcrypt. Si vienes de la v2.0.0, tu cuenta se convierte sola con la misma contraseña, y el archivo anterior queda como `panel_auth.json.bak`.

### Qué puedes hacer desde el panel

- **Servidores**: ver todos con su estado, iniciarlos, detenerlos y reiniciarlos.
- **Nueva instancia**: un asistente de cuatro pasos (instancia, servidor, mundo y revisar) que al confirmar instala el servidor, genera `server.properties` y acepta el EULA de una vez, así la instancia queda lista para arrancar. Propone un puerto que no use otra instancia y deja poner una semilla. Si cierras la página a la mitad, la instalación sigue, y la instancia retoma el asistente desde lo que le falte.
- **Instalación**: cambiar el tipo de servidor, la versión de Minecraft o la del loader de una instancia que ya existe, con las mismas listas y validaciones que el menú. La descarga muestra su avance y sigue en segundo plano aunque cierres la pestaña.
- **Consola**: la salida en vivo y un campo para mandar comandos. Si a la instancia le falta algo para arrancar aparece arriba con el botón que lo resuelve: volver al asistente si falta instalar, el mundo o el EULA, o conseguir un Java compatible.
- **Jugadores y consumo**: quién está conectado y cuánta RAM y CPU usa cada servidor, al día cada pocos segundos, y cuánto ocupa la instancia en el disco.
- **Actividad**: los arranques, caídas, entradas y salidas de jugadores y demás eventos del servidor, hasta los últimos 200 desde que se abrió el panel.
- **Pestaña Jugadores**: los conectados con botones para expulsar, banear, dar o quitar OP y sumar o sacar de la whitelist, y las listas de operadores, baneados (con el motivo) y whitelist, desde donde se puede quitar el OP, desbanear o sacar a alguien. También puedes dar OP, banear o sumar a la whitelist a alguien que no está conectado. Al expulsar o banear puedes escribir un motivo, que ve el jugador. Las acciones necesitan el servidor corriendo, porque se mandan como comandos a su consola; las listas se ven igual con el servidor detenido.
- **Complementos**: en Paper y Arclight, buscar plugins a la vez en [Hangar](https://hangar.papermc.io), el repositorio de PaperMC, y en [SpigotMC](https://www.spigotmc.org/resources/), e instalarlos en un clic. De Hangar solo aparecen los que declaran funcionar en la versión de Minecraft de la instancia, se instalan junto con los plugins que necesiten y cada archivo se comprueba con su checksum. SpigotMC no deja que los programas busquen ni descarguen, así que se usa [Spiget](https://spiget.org), una copia pública de la comunidad: no hay checksum, se avisa si el plugin no declara tu versión y, si necesita otros, te dice cuáles instalar primero. Los que se descargan desde el sitio de su autor hay que bajarlos de ahí y subirlos. El buscador se puede filtrar por sitio, por versión de Minecraft y por los que se instalan sin salir del panel. En cada plugin se puede elegir qué versión instalar, o cambiar la que ya tienes por otra con el servidor detenido; de SpigotMC el panel solo puede bajar la última, y para las demás da el enlace. También se pueden subir plugins y mods (`.jar`), con el botón o arrastrándolos a su lista, activarlos, desactivarlos y borrarlos, de a uno o varios a la vez. Subir se puede con el servidor andando; se cargan al reiniciar. Un mod que activas a mano queda protegido en `mods_whitelist.txt`.
- **Archivos**: toda la carpeta de la instancia, con el mundo, los registros y la configuración de los plugins. Se pueden abrir y editar los archivos de texto de hasta 1 MB, subir (con el botón o arrastrándolos a la carpeta abierta), descargar y borrar. Borrar pide el servidor detenido.
- **Icono y mensaje del servidor**: arriba de los ajustes de la instancia, tal como se ven en la lista de Minecraft. El icono puede ser cualquier imagen, que el panel deja en 64×64, y el mensaje se edita con sus colores. Los ve quien juega después de reiniciar el servidor.
- **server.properties**, dentro de los ajustes de la instancia: lo más usado a la vista y el resto en "Mostrar opciones avanzadas". Se puede editar cualquier clave del archivo, que conserva sus comentarios y su orden. Los cambios se aplican al reiniciar.
- **Ajustes de cada instancia**: RAM, túnel y puerto, y borrarla.
- **Apariencia**: idioma del panel y tema de colores (Tierra, Pizarra, Cerezo, Océano o Crimson). También puedes importar un tema propio en JSON con `name`, `base` (`dirt`, `slate`, `cherry`, `ocean` o `crimson`) y `colors`; los colores que no pongas salen del tema base, y exportar un tema te da la plantilla con todas las claves. Se guarda en el navegador, no en `config.json`. También se puede poner de fondo un bloque de Minecraft: las texturas son de Mojang y no vienen con el programa, así que un administrador las descarga una vez desde sus servidores oficiales (unos 30 MB) y quedan en `textures/`. Por defecto el bloque acompaña al tema; cada uno puede elegir otro o dejar el color liso.
- **Ajustes generales**: lo mismo que `config.json` (Java y RAM por defecto, idioma del menú, aviso de versiones nuevas), descargar Playit y ngrok, el token de ngrok y el estado de Playit. Los cambios se aplican la próxima vez que inicies cada servidor. Si hay una versión nueva del programa, el panel la avisa abajo a la izquierda.

Si el servidor se cae, el panel lo reinicia solo a los 10 segundos, igual que el menú. Si se cae 5 veces en 10 minutos deja de intentarlo hasta que lo inicies a mano, y si la caída fue por la versión de Java no lo reintenta y te ofrece conseguir uno compatible. Mientras siga caído sale un aviso rojo en su tarjeta y en su página, con la hora, el motivo y un botón para ver el informe de Minecraft o el final de la consola. Si se recuperó solo el aviso es amarillo y se puede cerrar. Queda guardado aunque reinicies el panel, hasta que inicies el servidor a mano.

### Playit desde el panel

En el panel, Playit no abre una ventana propia como en el menú de Windows: corre de fondo y escribe su salida en `playit.log`. La primera vez que inicias un servidor con Playit, el panel muestra arriba el link para vincular el agente a tu cuenta, tanto en la lista de servidores como en la instancia y en Ajustes. Cuando lo vinculas desaparece, y en Ajustes ves cuántos túneles tiene tu cuenta. Si dice 0, crea uno para Minecraft Java desde [playit.gg](https://playit.gg/account/tunnels).

### Abrirlo desde otro dispositivo

Por defecto el panel solo escucha en la misma máquina (`127.0.0.1:8080`). Para usarlo desde el celular u otro PC hay que abrirlo a la red con `--addr`, y **conviene hacerlo con HTTPS**: sin cifrar, la contraseña y la sesión viajan legibles para cualquiera en la misma red. Si lo abres a la red sin HTTPS, la consola te lo advierte al arrancar.

Algunas formas de hacerlo, de la más simple a la más manual:

- **Tailscale**: si instalas [Tailscale](https://tailscale.com) en la máquina del servidor y en tus dispositivos, quedan en una red privada cifrada entre ellos. Arranca el panel con `--addr 0.0.0.0:8080` y entra con la IP de Tailscale de la máquina. Nadie fuera de tu red de Tailscale puede llegar al panel.
- **Un túnel con HTTPS**, como [Cloudflare Tunnel](https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/): deja el panel en `127.0.0.1:8080` y el túnel lo publica con HTTPS en un dominio tuyo.
- **Un proxy inverso** (Caddy, nginx) con certificado, delante del panel en `127.0.0.1:8080`.
- **HTTPS directo**, si ya tienes un certificado para tu dominio:

  ```bash
  msm serve --addr 0.0.0.0:8443 --tls-cert cert.pem --tls-key key.pem
  ```

Otras protecciones que trae siempre: después de 5 contraseñas incorrectas desde la misma IP el login queda bloqueado 15 minutos, las sesiones duran 12 horas (30 días con "mantener la sesión") aunque reinicies el panel, y cambiar una contraseña cierra las demás sesiones de esa cuenta.

| Opción | Qué hace |
|---|---|
| `--addr` | Dirección y puerto donde escucha. Por defecto `127.0.0.1:8080`; `0.0.0.0:8080` lo abre a la red. |
| `--tls-cert`, `--tls-key` | Certificado y clave para servir HTTPS. Van juntos. |

### Usuarios y permisos

Un administrador puede todo. Desde **Usuarios** arma los roles y crea las demás cuentas, con una contraseña temporal que cada persona cambia al entrar.

Un **rol** es un nombre más los permisos que marques, y a cada usuario se le da uno por instancia. Las instancias donde no tiene rol ni siquiera le aparecen. Por ejemplo, un rol con solo "Iniciar" deja prender ese servidor y nada más.

| Permiso | |
|---|---|
| Iniciar, Detener, Reiniciar | Van por separado. |
| Ver jugadores y consumo | Quién está conectado, CPU, RAM, tamaño y los eventos. |
| Leer la consola | Muestra las IP de los jugadores. |
| Mandar comandos | Incluye dar y quitar OP, y leer la consola. |
| Expulsar, banear y whitelist | Incluye ver los jugadores. |
| Cambiar RAM y puerto | |
| Cambiar el túnel | |
| Editar `server.properties` | Incluye el icono y el mensaje del servidor. |
| Instalar versiones y reparar Java | |
| Subir y borrar plugins y mods | **Ejecutan código en la máquina del panel**: dalo solo a gente de confianza. |
| Ver y descargar todos los archivos | Incluye los registros, con las IP de los jugadores, y las claves de `server.properties`. |
| Editar, subir y borrar archivos | **Ejecuta código en la máquina del panel**, porque puede dejar plugins y mods. Incluye verlos. |
| Borrar la instancia | |

Cualquier rol deja ver la instancia, si está encendida y su dirección. Los cambios a un rol se aplican al instante. Crear instancias, los ajustes generales y manejar usuarios son solo de los administradores.

Cada uno cambia su contraseña en Ajustes → Mi cuenta. Si un usuario la olvida, un administrador le pone otra temporal desde Usuarios. Si la olvida un administrador, se recupera desde la consola, incluso con el panel abierto:

```bash
msm passwd admin
```

El menú de consola no pide cuenta: quien tiene acceso a la máquina ya puede todo.

## `config.json`

Vive al lado del ejecutable y se genera solo la primera vez. Lo mismo vale para todo lo demás que crea el programa (`instances/`, `runtimes/`, `textures/`, el registro de Playit, `panel_users.json` y `panel_sessions.json`). Casi todo se puede cambiar también desde Ajustes en el panel web.

| Campo | Qué hace |
|---|---|
| `java_path` | Java que se usa por defecto si una instancia no tiene uno propio. `"java"` a secas usa el que esté en el `PATH`. |
| `jar_name` | Nombre del jar del servidor dentro de cada instancia (por defecto `server.jar`). |
| `ram_gb` | RAM por defecto para instancias nuevas, en GB. |
| `playit_path` | Dónde está (o se va a descargar) el binario de Playit (`playit.exe` en Windows, `playit` en Linux). |
| `ngrok_path` | Dónde está (o se va a descargar) el binario de ngrok (`ngrok.exe` en Windows, `ngrok` en Linux). |
| `ngrok_authtoken` | Token de cuenta de ngrok, sacado de [dashboard.ngrok.com/get-started/your-authtoken](https://dashboard.ngrok.com/get-started/your-authtoken). Vacío por defecto; sin esto ninguna instancia puede usar ngrok como túnel. |
| `disable_update_check` | `true` para no chequear versión nueva al arrancar. Por defecto (`false`/ausente) chequea siempre. |
| `language` | Idioma de los mensajes del programa: `es` o `en`. Vacío o ausente sigue el idioma del sistema (en Windows el de la interfaz; en Linux y macOS `LANGUAGE`, `LC_ALL`, `LC_MESSAGES` o `LANG`), e inglés si no es ninguno de los dos. El panel web tiene su propio idioma: por defecto el del sistema, y se cambia en Ajustes → Apariencia. |

Cada instancia puede pisar su propia RAM, puerto, versión de Java y túnel sin tocar este archivo global (se guarda en su `instance.json`).

## Qué hace automáticamente

- **Mods client-only**: escanea la carpeta `mods/` y deshabilita (`.jar` → `.jar.disabled`) los mods marcados como exclusivos de cliente, para que no rompan el arranque del servidor. En Fabric usa el campo `environment` de `fabric.mod.json`, y en Quilt el campo `minecraft.environment` de `quilt.mod.json` (Quilt también carga mods de Fabric, que se leen igual que en Fabric). En Forge y NeoForge se usan dos marcas de `mods.toml`/`neoforge.mods.toml`: `clientSideOnly=true`, la oficial de Forge, y la convención de herramientas como ServerPackCreator, un mod que se autodeclara como su propia dependencia con `side="CLIENT"`. Los que no declaran nada se reconocen recién si hacen caer el servidor (ver el punto siguiente). Si algún mod se detecta mal, se puede proteger agregándolo a `mods_whitelist.txt` (se genera solo en la raíz de la instancia): un nombre de archivo `.jar` por línea, con o sin extensión, sin importar mayúsculas. Para el caso inverso —un mod de cliente que no se autodeclara y por eso no se detecta— está `mods_blacklist.txt`, con el mismo formato: lo que listes ahí se deshabilita siempre, sin mirar el `.jar`. Si un mod aparece en las dos listas, gana la whitelist.
- **Mods de cliente que no lo declaran** (solo desde el panel): si el servidor se cae al arrancar porque un mod pide clases que solo existen en el cliente, se busca cuál fue en el informe y en la consola, se desactiva y se vuelve a intentar. Si hay dudas, si otro mod lo necesita, si está en `mods_whitelist.txt` o si el servidor pudo haber encendido antes con él, no se toca: el aviso de caída lo muestra con un botón para desactivarlo, porque sacar un mod que agrega bloques los borra del mundo. Los mods con los que el servidor llegó a encender se anotan en `msm_mods.json`.
- **Recuperar instancias Forge y NeoForge**: desde Forge 1.17, y en todo NeoForge, el instalador no deja un `server.jar`; el comando de arranque se guarda en `instance.json`. Si ese archivo se pierde, o queda sin el comando, al arrancar la instancia el programa busca la instalación en disco —primero en el `run.bat`/`run.sh` que dejó el instalador y, si no hay, en `libraries/`—, te muestra qué encontró y te pregunta si reconstruir el `instance.json`. Se recuperan el loader, las versiones y el comando de arranque; la RAM y el túnel quedan como estuvieran en el `instance.json`, o con los valores globales si no existía. Si hay más de una versión instalada y ningún script que diga cuál es la actual, no adivina: sigue con el flujo de siempre, que ofrece reinstalar.
- **Reinicio automático**: si el servidor se cae de forma abrupta (no por ti), se reinicia solo a los 10 segundos (cancelable con `Ctrl+C`). Si detecta que el problema fue una versión de Java incompatible, te ofrece resolverlo ahí mismo antes de reintentar.
- **Java antes de arrancar**: si el Java de la instancia ya no existe (porque se actualizó a otra carpeta o moviste el programa), o si existe pero no es compatible con la versión, te ofrece conseguir uno antes de arrancar el servidor. Si es incompatible y prefieres no cambiarlo, arranca igual con el que tienes.
- **Túnel**: se elige por instancia (`tunnel_provider` en `instance.json`, editable desde el menú de actualización). Sin ese campo (instancias creadas antes de que existiera esta opción) se sigue tratando como Playit, para no cambiar el comportamiento que ya tenían. Con Playit, si tienes el binario configurado, se comparte un único agente entre todas las instancias que lo usen al mismo tiempo — no se abre uno por cada servidor, y se cierra solo cuando cierras la última instancia que lo estaba usando. Con ngrok cada instancia lanza su propio proceso, porque el puerto se le pasa por línea de comandos en cada arranque en vez de configurarse del lado de la cuenta como en Playit.
- **Actualización de la herramienta**: al arrancar, chequea contra los [Releases](../../releases) de este repositorio si hay una versión más nueva. Si la hay, pregunta antes de hacer nada; si aceptas, descarga el binario correspondiente (verificando su checksum contra el digest que publica GitHub) y lo deja instalado en el lugar del actual — el ejecutable viejo queda al lado como `.old` por si el nuevo no arranca. Hace falta reiniciar la herramienta para que tome el cambio. Se puede desactivar con `disable_update_check`. Una build compilada a mano sin el flag de versión (ver más abajo) nunca chequea, porque no tiene con qué comparar.

## Compilar desde el código fuente

Necesitas [Go 1.27+](https://go.dev/dl/) y [Node.js 22.12+](https://nodejs.org/) (el CI usa la versión de `web/.nvmrc`). El panel web está en `web/` y el código de Go en `core/`.

Primero se genera el panel, porque Go lo embebe dentro del ejecutable. El build queda en `core/internal/web/dist/app/`, que no se sube al repo:

```bash
cd web
npm ci
npm run build
```

Si te saltas este paso el ejecutable compila igual, pero `msm serve` muestra un aviso de cómo generar el panel en vez del panel. El menú de consola funciona igual con o sin él.

Después se compila Go. Los comandos se corren desde `core/`, y los binarios quedan en `builds/`, en la raíz del repo:

```bash
cd core

# Windows
go build -o ../builds/msm-windows-amd64.exe ./cmd

# Linux
go build -o ../builds/msm-linux-amd64 ./cmd

# Cross-compilar Windows desde Linux (o al revés) sin instalar nada más:
GOOS=windows GOARCH=amd64 go build -o ../builds/msm-windows-amd64.exe ./cmd
GOOS=linux   GOARCH=amd64 go build -o ../builds/msm-linux-amd64       ./cmd
```

Una build así queda identificada como `dev` y nunca va a ofrecer actualizarse sola (no tiene versión contra la cual comparar). Los releases oficiales se compilan pisando esa versión:

```bash
go build -ldflags "-X main.version=vx.x.x" -o ../builds/msm-windows-amd64.exe ./cmd
```

Para trabajar en el panel, deja `msm serve` corriendo en el puerto 8080 y en otra terminal corre `npm run dev` dentro de `web/`: Vite recarga los cambios al instante y le pasa las llamadas a `/api` al panel. Antes de subir cambios conviene correr `npm run check:locales`, que revisa que el español y el inglés tengan los mismos textos, y `npm run lint`.

El ícono del `.exe` viene de `core/cmd/rsrc_windows_amd64.syso`, que está versionado y `go build` enlaza solo al compilar para Windows, así que no hace falta nada extra. Sólo hay que regenerarlo si cambias el ícono en `core/winres/`. Desde `core/`:

```bash
go install github.com/tc-hib/go-winres@latest
go-winres make --arch amd64 --in winres/winres.json --out cmd/rsrc
```

## Créditos

Ícono: [cubo-de-hierba-minecraft](https://icons8.com/icon/XfjNd4vkhBBy/cubo-de-hierba-minecraft) icon by [Icons8](https://icons8.com).

Fuente del panel web: [Monocraft](https://github.com/IdreesInc/Monocraft) de Idrees Hassan, bajo la [SIL Open Font License 1.1](web/public/fonts/Monocraft-LICENSE.txt).

## Licencia

MIT — ver [LICENSE](./LICENSE).
