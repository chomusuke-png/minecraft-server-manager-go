# Funciones pendientes

## Dejar el panel como lo principal

El menú de consola se quedó atrás: no tiene backups, tareas, buscador de plugins, jugadores ni roles, y tiene su propia forma de ejecutar los servidores. Para poder quitarlo:

1. Un botón **Actualizar** en el panel. Hoy solo avisa que hay una versión nueva, y se instala desde el menú.
2. Que el programa sin argumentos, o con doble clic, abra el panel y el navegador. El menú queda en `msm menu`, con un aviso de que se va.
3. Quitar el menú y dejar los comandos sueltos: `msm serve` y `msm passwd`. Rompe lo que alguien puede estar usando, así que va en una versión 4.0.0.

## Prender con la máquina

Conviene hacerlo después de los dos primeros pasos de [arriba](#dejar-el-panel-como-lo-principal). Son dos opciones:

- En los ajustes generales, abrir el panel al encender el equipo. En Windows, al iniciar sesión, sin permisos de administrador ni una ventana abierta. En Linux, un servicio de systemd.
- En los ajustes de cada servidor, encenderlo junto con el panel.

A tener en cuenta en Windows:

- Para que arranque sin que nadie inicie sesión hace falta un permiso de administrador.
- Al apagar el equipo da pocos segundos para cerrarse, y un mundo grande puede no alcanzar a guardarse. Hay que probarlo, y quizá pedirle que espere.

## Docker

Una imagen oficial para tener el panel en un VPS o un NAS con un solo comando. Por etapas:

1. Poder elegir la carpeta de los datos. Hoy todo queda al lado del ejecutable, y en un contenedor tiene que ir en un volumen aparte para no perderse al actualizar la imagen.
2. La imagen, solo con el panel: el Java de cada versión se sigue descargando solo y queda en el volumen. Se publica en GitHub con cada versión, para amd64 y, si se puede, también arm64.
3. Un `docker-compose.yml` de ejemplo y su página en la documentación.

A tener en cuenta:

- El código para crear el administrador sale en `docker logs`.
- Hay que abrir el puerto del panel y uno por cada servidor. Conviene reservar un rango, como del 25565 al 25575, o usar un túnel.
- `docker stop` corta a los 10 segundos, y guardar los mundos puede tardar más: el ejemplo tiene que darle unos 2 minutos.
- El programa no se actualiza desde adentro: se baja la imagen nueva.
- Con la opción de reinicio de Docker, el panel vuelve al encender la máquina. Los servidores necesitan además encenderse [junto con el panel](#prender-con-la-máquina).
- Revisar que la CPU y la RAM respeten el límite del contenedor, y que un cierre brusco no deje las instancias marcadas como en uso.

## Backups en la nube

Las [copias](backups.md) quedan en el mismo equipo, o en otro disco. Falta poder subirlas a otro lado, por si se pierde la máquina entera. Ahí sí van a necesitar una clave.

## Dominio propio, lo que falta

Ya se puede [usar un dominio propio](own-domain.md) creando los registros a mano. Quedan:

1. Cloudflare automático: con un token limitado al dominio, el panel crea los registros y actualiza la IP cuando cambia. El proxy de Cloudflare debe quedar apagado.
2. Dominio sobre Playit o ngrok, con el SRV apuntando a la dirección del túnel. La de ngrok puede cambiar al reiniciar, así que habría que actualizarlo en cada arranque.
3. Abrir el puerto solo (UPnP), opcional porque muchos routers lo traen apagado.

## Buscador de mods

La pestaña Complementos ya busca plugins en Hangar, Modrinth y SpigotMC. Falta lo mismo para mods, que se puede hacer sobre lo que ya hay para Modrinth.

- Mostrar solo lo compatible con la versión y el loader de la instancia.
- Instalar en un clic, junto con las dependencias obligatorias.

## Importar un modpack

Crear una instancia a partir de un modpack, desde el primer paso del asistente: "Desde cero" o "Desde un modpack".

1. Modrinth: buscarlo ahí mismo o subir un `.mrpack`. El archivo dice el loader, la versión y qué mods van en el servidor, así que se completan solos el nombre y el icono, y el paso Servidor no aparece.
2. CurseForge: su API pide una clave, y algunos mods no dejan que otros programas los descarguen.
3. Actualizarlo a otra versión sin perder el mundo, con la [copia automática](backups.md#copias-automáticas) de por medio.

## Sonido al encender un servidor

La [notificación](web-panel.md#notificaciones) de que un servidor ya inició podría sonar, como en Aternos.

- El sonido de subir de nivel de Minecraft. Se baja de Mojang como un archivo suelto y liviano.
- Un tono propio de respaldo, hecho por código, si todavía no se descargó o si el navegador no lee ese formato.
- En Ajustes: activarlo, el volumen y un botón para probarlo.
- El navegador no deja sonar nada hasta que se haga un clic en la página.
- Más adelante, otro distinto cuando un servidor se cae.

## Integración con Discord

Enterarse de lo que pasa en los servidores sin tener el panel abierto. Por etapas:

1. Avisos en un canal, con un webhook por servidor: encendido, apagado, caído con su motivo, y quién entra o sale. Se elige cuáles mandar. No hace falta crear un bot.
2. Un bot para usar el servidor desde Discord: ver el estado y quién está conectado, iniciarlo, detenerlo y reiniciarlo, según el rol de cada persona.
3. Unir el chat del juego con un canal, en los dos sentidos.

La dirección del webhook y el token del bot son secretos: quien los tenga puede escribir en el canal o manejar el bot. El panel no debe volver a mostrarlos después de guardarlos.

## Integración con LuckPerms

Igual que con [Chunky](web-panel.md#chunky): si un servidor lo tiene instalado, se maneja desde el panel.

- Abrir su editor web.
- Poner o quitar a un jugador de un grupo desde la pestaña Jugadores.

## Proxy con Velocity

Unir varios servidores detrás de una sola dirección: se entra al proxy y se pasa de uno a otro con `/server`, sin desconectarse. Hace falta un solo puerto o túnel para todos.

Por etapas:

1. Velocity como un tipo de instancia más: instalarlo, iniciarlo, detenerlo y ver su consola. No tiene mundo, EULA ni `server.properties`; su configuración es `velocity.toml`, y las versiones 4 piden Java 25.
2. Red: elegir desde el proxy qué instancias van detrás, en qué orden y a cuál se entra primero. El panel escribe `velocity.toml` y deja preparado cada servidor.
3. Plugins de Velocity en el buscador. No son los mismos que los de Paper.
4. Dominio propio: que `survival.tudominio.com` y `creativo.tudominio.com` entren por el mismo puerto y el proxy los reparta.

A tener en cuenta:

- Los servidores de atrás dejan de revisar las cuentas (`online-mode=false`), porque lo hace el proxy. Si alguien pudiera entrar directo a uno, se haría pasar por cualquiera, incluido un operador: el panel tiene que dejarlos escuchando solo en `127.0.0.1` y compartir la clave de Velocity.
- Paper lo trae incorporado. Fabric, Forge, NeoForge y Arclight sobre ellos necesitan un mod para recibir los datos del proxy, y Vanilla no puede.
- Los jugadores tienen que poder entrar a todos con la misma versión y los mismos mods.
- El proxy y los servidores se inician en orden, y cada uno usa su propia RAM.
