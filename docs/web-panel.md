# El panel web

Se abre con `msm serve` y queda en `http://127.0.0.1:8080`. Los servidores que inicies desde él siguen corriendo mientras el panel esté abierto; `Ctrl+C` en esa consola los detiene a todos guardando los mundos.

Para usarlo desde otro dispositivo, ver [Acceso remoto](remote-access.md).

## Primera vez

La consola muestra un código de un solo uso:

```
[*] Todavía no hay administrador. Ábrelo en el navegador y usa este código para crearlo: 42fa59c56e24
```

El navegador te pide ese código, un usuario y una contraseña de al menos 8 caracteres. Así nadie más puede quedarse con el panel si lo abriste a la red antes de crear la cuenta. Esa primera cuenta es la del administrador.

Si vienes de la v2.0.0, tu cuenta se convierte sola con la misma contraseña, y el archivo anterior queda como `panel_auth.json.bak`.

## Moverse por el panel

El menú está a la izquierda, con tus servidores y un punto que dice si están encendidos. El que abras se despliega con sus secciones, y al pasar a otro sigues en la misma. **Servidores**, arriba de la lista, lleva a la página con todos.

Abajo está tu perfil: la llave inglesa abre los ajustes del panel, el icono de usuario tu cuenta, y el último cierra la sesión. A los administradores, el icono de usuario les muestra también **Usuarios**. En esta documentación, "Ajustes → algo" son siempre los del panel; los de cada servidor están en su menú.

En pantallas angostas, como las de un celular, el menú es un botón abajo que dice dónde estás: al tocarlo sube una hoja con todo eso.

## Servidores

La página principal muestra todas las instancias con su estado, y los totales de jugadores conectados, espacio en disco, CPU y RAM. Los de CPU y RAM dicen también a cuánto está la máquina entera, contando los demás programas, y arden desde el 80 %. Desde ahí se inician, detienen y reinician.

**Nueva instancia** es un asistente de cuatro pasos: instancia, servidor, mundo y revisar. Al confirmar instala el servidor, genera `server.properties` y acepta el EULA. Propone un puerto libre, avisa si eliges uno que ya usa otro servidor u otro programa del equipo, y tiene un dado que pone uno libre al azar. También deja poner una semilla, y el icono y el mensaje con el mismo editor de Ajustes. Si cierras la página a la mitad, la instalación sigue, y el asistente retoma desde lo que falte.

## Dentro de una instancia

- **Consola**: la salida en vivo y un campo para mandar comandos. Si falta algo para arrancar, aparece arriba con el botón que lo resuelve. Al costado están el consumo, los datos del mundo y la conexión. Los del mundo son los días que lleva, el tiempo que estuvo corriendo, la dificultad y la semilla, y salen de lo último que guardó el servidor, así que pueden ir unos minutos atrasados.
- **Jugadores**: expulsar, banear, dar o quitar OP y manejar la whitelist, también con gente que no está conectada. La cabeza de cada uno sale de la skin que tenga puesta con SkinsRestorer o, si no, de su cuenta en los servidores de Mojang. Los que no tienen ninguna de las dos muestran su inicial. Si SkinsRestorer usa una base de datos, el panel no ve sus skins. Las acciones necesitan el servidor corriendo, porque se mandan como comandos a su consola; las listas se ven igual con el servidor detenido. También están todos los que han entrado alguna vez, con sus horas jugadas, muertes y última visita. Al tocar a uno se abre su ficha: qué mina, fabrica y mata más, de qué muere, cuánto viajó y más. Sale de las estadísticas que guarda el juego cada pocos minutos, desde Minecraft 1.13. Los nombres de bloques y mobs en español se bajan de Mojang la primera vez, y a Mojang se le pregunta también el nombre de las cuentas que el servidor ya no recuerda.
- **Actividad**: arranques, caídas, entradas y salidas de jugadores. Guarda los últimos 200 eventos desde que se abrió el panel.
- **Complementos**: plugins y mods, ver [más abajo](#complementos).
- **Mundos**: subir, crear, descargar, elegir cuál usa el servidor y cambiar sus reglas, ver [más abajo](#mundos).
- **Archivos**: toda la carpeta de la instancia. Se editan los archivos de texto de hasta 1 MB, y se puede subir (con el botón o arrastrándolos a la carpeta abierta), descargar y borrar. Borrar pide el servidor detenido.
- **Backups**: hacer, restaurar, descargar y borrar copias, ver [Backups](backups.md).
- **Tareas**: lo que el servidor hace solo, ver [más abajo](#tareas-programadas).
- **Ajustes**: la versión del servidor (el tipo, la de Minecraft o la del loader; la descarga sigue aunque cierres la página), el icono (cualquier imagen, el panel la deja en 64×64) y el mensaje del servidor con sus colores, RAM, túnel, puerto, `server.properties` y borrar la instancia. Se puede editar cualquier clave de `server.properties`, y el archivo conserva sus comentarios y su orden. Los cambios se aplican al reiniciar.

## Complementos

Se pueden subir plugins y mods (`.jar`), con el botón o arrastrándolos a su lista, activarlos, desactivarlos y borrarlos, de a uno o varios a la vez. Los que subas con el servidor andando se cargan al reiniciar. Un mod que activas a mano queda protegido en `mods_whitelist.txt`.

En Paper y Arclight también hay un buscador de plugins, con una pestaña por sitio: Modrinth, Paper (que usa Hangar) y Spigot. Las búsquedas se guardan 5 minutos.

| | [Hangar](https://hangar.papermc.io) y [Modrinth](https://modrinth.com/plugins) | [SpigotMC](https://www.spigotmc.org/resources/) |
|---|---|---|
| De dónde se baja | Del mismo sitio | De [Spiget](https://spiget.org), una copia de la comunidad, porque SpigotMC no deja que los programas descarguen |
| Compatibilidad | Solo aparecen los de tu versión de Minecraft | Avisa si el plugin no declara tu versión |
| Dependencias | Se instalan solas, y se activan si estaban desactivadas | Te dice cuáles instalar primero |
| Checksum | Se comprueba | No hay |
| Versiones | Cualquiera | Solo la última; para las demás da el enlace |

La versión de un plugin ya instalado se cambia con el servidor detenido. Los que solo se descargan desde el sitio de su autor hay que bajarlos de ahí y subirlos.

En Fabric, Quilt, Forge, NeoForge y Arclight hay un buscador igual para mods, en [Modrinth](https://modrinth.com/mods) y [CurseForge](https://www.curseforge.com/minecraft/search?class=mc-mods). Muestra solo los que declaran tu versión de Minecraft y tu loader (en Quilt también los de Fabric, y en Arclight los del loader sobre el que corre). Cada mod se instala con los que necesita, activando los que estuvieran desactivados, y se comprueba con su checksum.

- **CurseForge pide una clave de API**: se consigue gratis en [console.curseforge.com](https://console.curseforge.com/), es personal y se pone en Ajustes → Conexiones. Sin ella se busca solo en Modrinth.
- Algunos autores de CurseForge no dejan que otros programas descarguen sus mods: esos hay que bajarlos de su página y subirlos.
- Un mod que solo sirve en el cliente no se instala. CurseForge no avisa cuáles son en los resultados: se sabe al descargarlo.

### Integraciones con plugins

El panel trae ventanas para manejar Chunky, LuckPerms, spark, BlueMap, Simple Voice Chat y Plasmo Voice en los servidores que los tengan. Vienen activadas, y un administrador puede desactivar las que no use en Ajustes → Integraciones. El plugin sigue instalado y funcionando.

### Chunky

Si un servidor tiene Chunky, como plugin o como mod, en su fila aparece un botón **Abrir**, que ven quienes también pueden mandar comandos. En la consola, al lado de Enviar, hay un botón con una pieza que lleva a lo mismo. Desde ahí se genera el mundo por adelantado, para que no haya tirones cuando alguien explora zonas nuevas. Se elige el mundo, la forma, el radio y el centro, y se ve el avance con lo que falta. Se puede pausar y seguir otro día, aunque se reinicie el servidor. En [Mundos](#mundos) también sale el avance de cada uno, con un botón que abre lo mismo.

### LuckPerms

Si un servidor tiene LuckPerms, como plugin o como mod, se abre igual que Chunky. Necesita el servidor encendido.

- **Grupos**: crearlos, borrarlos, y agregarles o quitarles permisos. Un permiso negado queda prohibido aunque otro grupo de menos peso lo permita.
- **Jugadores**: meterlos o sacarlos de un grupo, para siempre, por 7 días o por 30. Si alguien no sale en la lista, se escribe su nombre: tiene que haber entrado al menos una vez. En **Jugadores**, en el menú del servidor, también se ven los grupos de cada uno, con un botón que lleva aquí.
- **Editor web**: abre el editor oficial de LuckPerms, para lo demás: permisos por mundo, prefijos, herencia y rangos. Sube los grupos, los permisos y los nombres de los jugadores a los servidores de LuckPerms. La primera vez en cada navegador, el panel pregunta si eres tú y muestra un código, que tiene que ser el mismo que sale en el editor. Sin confirmarlo, los cambios no llegan.

El panel lee los datos con `lp export` y borra el archivo enseguida, así que en la consola quedan unas líneas cada vez.

### spark

Si un servidor tiene spark, como plugin o como mod, se abre igual que Chunky. Paper ya lo trae desde la 1.21: ahí no sale en la lista de plugins, pero sí en el botón de la consola, después del primer inicio.

- **Cómo anda**: los ticks por segundo, lo que tarda cada tick y el CPU. Se piden al abrir la ventana y con el botón de actualizar.
- **Buscar qué lo frena**: mide durante 30 segundos, 1 minuto o 5, y deja un informe con lo que más tiempo gasta. Se puede medir solo los tirones, los ticks de más de 50 ms. El informe se sube a los servidores de spark con los plugins o mods y la configuración del servidor.

### BlueMap

Si un servidor tiene BlueMap, como plugin o como mod, aparece **Mapa** en su menú: el mundo en 3D, con los jugadores en vivo. La ve quien puede ver los jugadores. Se maneja desde su ventana, que se abre desde ahí o igual que Chunky.

- **Activarlo**: BlueMap descarga un archivo de Minecraft, y para eso hay que aceptar el contrato de Mojang. El panel lo pregunta una sola vez.
- **Lo que dibuja**: se ve el avance y se puede pausar todo, congelar un mapa para que no se actualice, o borrarlo y rehacerlo. El mundo no se toca. La primera vez puede tardar horas en un mundo grande.
- **Quién lo ve**: al activarlo desde el panel, BlueMap atiende solo en la máquina del panel y el mapa se ve a través de él, también desde afuera. Si ya estaba activado de antes, su página queda abierta en la red, sin cuenta: la ventana lo avisa y tiene un botón para cerrarla.

"Abrir en otra pestaña" usa una dirección con una clave que dura un día, o hasta que cierres sesión: quien la tenga mientras tanto puede ver el mapa.

### Chat de voz

Simple Voice Chat y Plasmo Voice, como plugin o como mod, se abren igual que Chunky. Los jugadores también necesitan el mod en su juego.

La voz no entra por el puerto de Minecraft: usa otro, y por **UDP**. Por eso se puede jugar bien y no escuchar a nadie. La ventana dice si la voz arrancó y qué falta según cómo se entra al servidor:

- **Dominio propio**: hay que abrir también ese puerto UDP. Si el panel [abre el puerto solo](own-domain.md#abrir-el-puerto-solo), abre los dos.
- **Playit**: hace falta un segundo túnel para la voz. [Se crea con un botón](tunnels.md#desde-el-panel). Si lo haces a mano, su dirección, con el puerto, va en **Dirección pública**.
- **ngrok**: no sirve, porque no lleva UDP.

Cada servidor necesita un puerto de voz distinto: si dos usan el mismo, la ventana lo avisa y propone uno libre.

También se cambian las distancias y si se expulsa a quien no tenga el mod. En Simple Voice Chat, además, los grupos y las grabaciones, y los cambios se aplican al reiniciar. En Plasmo Voice se aplican al guardar, y con el servidor encendido se puede silenciar a los conectados.

## Mundos

Un servidor puede tener varios mundos guardados y usa uno a la vez. Cada uno tiene sus propios inventarios, posiciones y progreso. Los mundos son carpetas de la instancia, así que entran en los [backups](backups.md), y los que ya estuvieran ahí aparecen solos.

- **Subir**: un `.zip` de hasta 8 GB, con el botón o arrastrándolo. Sirve el de un solo jugador, el de otro servidor o el que entrega otro hosting, aunque el mundo venga adentro de otras carpetas; si trae varios, se agregan todos. Se puede con el servidor andando y nunca reemplaza a los que hay. Los de Bedrock no sirven: hay que convertirlos antes.
- **Usar**: cambia el mundo para el próximo inicio. Si lo abrió un Minecraft más nuevo que el del servidor, el panel avisa antes, porque se puede dañar.
- **Crear**: con nombre, semilla y tipo. Se genera al iniciar.
- **Descargar**: un `.zip` con el nether y el end adentro del mundo, como los guarda el juego. Se abre en un jugador y se puede volver a subir a cualquier servidor. En Paper, el nether y el end tienen además reglas y bordes propios, que ahí no van: para una copia exacta usa un backup.
- **Reglas**: las del juego (gamerules) para el mundo en uso, como conservar el inventario al morir o que las criaturas no rompan bloques. Se cambian con el servidor encendido y se aplican al guardar, también en el nether y el end. En Paper cada uno tiene las suyas, así que `gamerule` en la consola cambia solo las del mundo normal: si alguna quedó distinta, la ventana lo muestra y la iguala. Las opciones son las que tenga esa versión de Minecraft, más las que agreguen los mods.
- **Borrar** el que está en uso hace que el servidor cree otro al iniciar, con la semilla que diga `server.properties`.

Menos las reglas, y subir y descargar los que no están en uso, todo pide el servidor detenido.

Los plugins que guardan datos por mundo lo buscan por su nombre. Al cambiar de mundo o de nombre, los mapas de BlueMap o las zonas protegidas siguen apuntando al anterior hasta que los ajustes.

## Tareas programadas

Cada servidor puede hacer un backup, reiniciarse, encenderse, apagarse o mandar un comando, a una hora (todos los días o los que elijas) o cada cierto tiempo. Al reiniciar o apagar se puede avisar antes en el chat: con la anticipación que elijas, un minuto antes y diez segundos antes. El mensaje se puede cambiar, y `{tiempo}` se reemplaza por lo que falta.

- Corren mientras el panel esté abierto. Una de una hora fija que se pasó con el panel cerrado no se recupera; una de cada cierto tiempo que quedó atrasada corre al abrirlo.
- Las horas son las de la máquina del panel. Si estás en otra zona horaria, ahí mismo te dice qué hora es allá.
- Reiniciar, apagar y mandar comandos se saltan si el servidor está apagado. Si está ocupado, por ejemplo con una copia, esperan hasta media hora.
- Cada tarea muestra cuándo le toca y cómo le fue la última vez.

Para que un servidor quede encendido solo a ciertas horas, usa una tarea que lo encienda y otra que lo apague.

## Notificaciones

Salen en la esquina, en cualquier página del panel, y también cambian el título de la pestaña si estás en otra. Avisan cuando:

- Un servidor terminó de iniciar, o se cayó.
- Terminó o falló una instalación, una copia de seguridad o una restauración.
- Falló una tarea programada. De las copias programadas solo se avisa si fallan.
- Chunky terminó de generar un mundo.
- spark terminó de medir un servidor.
- Hay una versión nueva del panel, con un botón para [actualizarlo](automation.md#actualizaciones-del-programa). También lo ven solo los administradores.
- Queda poco disco donde están los servidores: menos de 5 GB, o del 10 % en discos chicos. Este lo ven solo los administradores.

Las de problemas se quedan hasta que las cierres. En Ajustes → Notificaciones se elige cuáles salen, y se guarda en cada navegador. Tiene que haber una pestaña del panel abierta.

## Usuarios y permisos

Un administrador puede todo. Desde **Usuarios** arma los roles y crea las demás cuentas, con una contraseña temporal que cada persona cambia al entrar.

Un **rol** es un nombre más los permisos que marques, y a cada usuario se le da uno por instancia. Las instancias donde no tiene rol no le aparecen. Los cambios a un rol se aplican al instante.

| Permiso | |
|---|---|
| Iniciar, Detener, Reiniciar | Van por separado. |
| Ver jugadores y consumo | Quién está conectado, las estadísticas de cada uno, el mapa de [BlueMap](#bluemap), CPU, RAM, tamaño y los eventos. |
| Leer la consola | Muestra las IP de los jugadores. |
| Mandar comandos | Incluye dar y quitar OP, leer la consola, cambiar las reglas del mundo (si también puede manejar los mundos) y usar [Chunky](#chunky), [LuckPerms](#luckperms), [spark](#spark), [BlueMap](#bluemap) y el [chat de voz](#chat-de-voz). |
| Expulsar, banear y whitelist | Incluye ver los jugadores. |
| Cambiar RAM y puerto | |
| Cambiar el túnel | |
| Editar `server.properties` | Incluye el icono y el mensaje del servidor, y ver la semilla del mundo. Para ver o cambiar RCON, el servidor de administración y los niveles de OP y de funciones también hace falta mandar comandos. |
| Instalar versiones y reparar Java | |
| Subir y borrar plugins y mods | **Ejecutan código en la máquina del panel**: dalo solo a gente de confianza. |
| Ver y descargar todos los archivos | Incluye los registros, con las IP de los jugadores, y las claves de `server.properties`. |
| Editar, subir y borrar archivos | **Ejecuta código en la máquina del panel**, porque puede dejar plugins y mods. Incluye verlos. |
| Manejar los mundos | Crear, subir, descargar, cambiar y borrar. |
| Hacer copias de seguridad | Incluye ver las que hay. Para descargarlas también hace falta ver los archivos. |
| Restaurar y borrar copias | Incluye hacerlas. |
| Programar tareas | Solo de lo que también puede hacer a mano. |
| Borrar la instancia | |

Cualquier rol deja ver la instancia, si está encendida y su dirección. Crear instancias, los ajustes generales y manejar usuarios son solo de los administradores.

### Verificación en dos pasos

En **Mi cuenta** se puede pedir, además de la contraseña, un código que cambia cada 30 segundos en una app del celular, como Google Authenticator o Aegis. Se activa escaneando un código QR. Cada cuenta elige si la usa, y conviene tenerla si el panel se abre a internet.

Al activarla da 10 códigos de respaldo. Con uno se entra igual si pierdes el celular, y cada uno sirve una sola vez.

Si alguien pierde las dos cosas, un administrador se la quita desde **Usuarios**. Si le pasa a un administrador, se quita desde la consola:

```bash
msm 2fa-off admin
```

Si un código correcto no funciona, casi siempre es porque la hora del celular o la del equipo del panel está corrida.

### Sesiones abiertas

**Mi cuenta** muestra dónde está abierta tu cuenta, con el navegador, la IP y la última vez que se usó, y deja cerrar una o todas las demás. Detrás de un proxy o un túnel, la IP que sale es la de ese programa, salvo que uses [`--trusted-proxy`](remote-access.md#detrás-de-un-proxy-o-un-túnel).

### Contraseñas olvidadas

Cada uno cambia la suya en **Mi cuenta**, con el icono de usuario de su perfil. Si un usuario la olvida, un administrador le pone otra temporal. Si la olvida un administrador, se recupera desde la consola, incluso con el panel abierto:

```bash
msm passwd admin
```

## Apariencia

Se elige en Ajustes → Apariencia. El tema, la fuente y el fondo quedan en tu cuenta y te siguen a cualquier dispositivo, salvo que ahí marques que use otra apariencia. El idioma se guarda en cada navegador. Los temas son Tierra, Pizarra, Cerezo, Océano, Crimson y Amatista.

**Aleatorio**, el que viene puesto, va pasando de un tema a otro con un fundido, cada el tiempo que elijas. Rota entre los que marques con la estrella o, si no hay ninguno, entre todos.

**Crear tema** abre un editor al costado: partes de cualquier tema, eliges siete colores y un bloque de fondo, y los demás tonos salen solos. El panel cambia mientras eliges y puedes seguir recorriéndolo, y avisa si algún texto queda difícil de leer. Nada se guarda hasta que tocas **Guardar tema**. Uno propio se cambia después con **Editar tema**.

También puedes importar uno en JSON, con `name`, `base` (`dirt`, `slate`, `cherry`, `ocean`, `crimson` o `amethyst`) y `colors`. Los colores que no pongas salen del tema base. Exportar un tema te da la plantilla con todas las claves. `block` es su bloque de fondo, con el nombre que tiene en Minecraft, como `mud_bricks`.

La fuente viene en Monocraft y puedes cambiarla por Atkinson, que es la más fácil de leer, Pixelify Sans, JetBrains Mono, VT323 o la de la mesa de encantamientos si te animas. Con esta última se siguen leyendo los avisos, lo que escribes y la opción para volver. La consola puede llevar otra distinta, que también usan los registros de caídas y el editor de archivos. Atkinson y Pixelify Sans no tienen todas las letras del mismo ancho, así que las tablas que imprimen algunos plugins salen desalineadas.

De fondo se puede poner un bloque de Minecraft. La primera vez que un administrador abre el panel en un dispositivo, un aviso ofrece descargarlos. Las texturas son de Mojang y no vienen con el programa: un administrador las descarga una vez desde sus servidores oficiales (unos 30 MB) y quedan en `textures/`. Con ellas viene también el fuego, que sale cuando un servidor se cae o cuando falta CPU o RAM. Por defecto el bloque acompaña al tema; cada uno puede elegir otro o dejar el color liso, y cuánto se oscurece para que se lea lo de encima.
