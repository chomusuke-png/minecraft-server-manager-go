# Dominio propio

Para que se entre a tu servidor con `survival.tudominio.com`, sin escribir el puerto. Necesitas un dominio comprado. Hay dos formas:

- **Abriendo un puerto** en tu router. **Tu IP queda a la vista** de quien conozca el dominio, y sin protección contra ataques.
- **[Sobre un túnel](#sobre-playit-o-ngrok)** de Playit o ngrok. No hay que abrir nada y tu IP no se ve.

## Abriendo un puerto

1. Al crear la instancia, elige **Dominio propio** como túnel: el asistente suma un paso para escribirlo. En una que ya existe, está en los Ajustes del servidor, con él detenido.
2. El panel muestra los registros DNS que hay que crear en el sitio donde lo compraste:
   - Un registro **A** con tu IP pública.
   - Un registro **SRV** con el puerto, solo si no es el 25565.
3. Abre ese puerto (TCP) en el router, hacia el equipo del servidor, y permítelo en el firewall. El router también [lo puede abrir solo](#abrir-el-puerto-solo).
4. Inicia el servidor y toca **Comprobar**. Revisa los dos registros y si se puede entrar desde fuera.

Cada servidor puede tener su propio nombre, como `survival.` y `creativo.`, mientras usen puertos distintos.

## Que el panel cree los registros

Si el DNS de tu dominio está en Cloudflare, que es gratis aunque lo hayas comprado en otro sitio:

1. [Crea un token](https://dash.cloudflare.com/profile/api-tokens) con los permisos **Zone: Read** y **DNS: Edit**, solo para ese dominio.
2. Pégalo en Ajustes → Conexiones → **Cloudflare**. Queda guardado en `config.json` y el panel no lo vuelve a mostrar.
3. En los Ajustes del servidor, toca **Crear los registros**.

Desde ahí el panel los mantiene: mientras el servidor está encendido revisa cada 5 minutos si cambió tu IP. Un cambio puede tardar unos 10 minutos en llegar.

- Solo toca los registros que creó para ese servidor, que en Cloudflare llevan el comentario `Block Machine: <servidor>`. Si ya había otros con ese nombre los muestra, y solo un administrador puede reemplazarlos.
- Los quita al borrar el servidor o cambiarle el dominio o el túnel.
- Solo funciona con el panel. Un servidor abierto desde el menú de consola no actualiza sus registros.

## Sobre Playit o ngrok

En los Ajustes del servidor, con uno de los dos como túnel, escribe tu dominio en **Dominio (opcional)**.

- **Playit**: con el agente vinculado, el panel [ya sabe la dirección](tunnels.md#desde-el-panel) de tu túnel. Si no la encuentra, pega la que muestra playit.gg en tu túnel de Minecraft Java. Con el token de Cloudflare el panel crea el registro al iniciar el servidor. Sin él, te muestra cuál crear a mano.
- **ngrok**: hace falta el token, porque la dirección cambia en cada arranque. Justo después de iniciar, a alguien le puede salir la anterior por un par de minutos.

Playit también vende dominios propios en su plan Premium. Esto no lo usa: es un registro en tu DNS que apunta a la dirección que ya tienes.

## Abrir el puerto solo

Marca **Abrir el puerto en el router al iniciar**. El panel se lo pide al router por UPnP, lo cierra al detener el servidor y avisa si el router no tiene una IP pública. Si el servidor tiene [chat de voz](web-panel.md#chat-de-voz), abre también su puerto UDP. Si el programa se cierra de golpe, casi todos los routers lo cierran solos en una hora.

Muchos routers traen UPnP apagado. Si no responde, el servidor inicia igual y hay que abrir el puerto a mano. El firewall del equipo no lo cambia.

## Si no funciona

- **El registro no se encuentra**: los nuevos pueden tardar de unos minutos a unas horas.
- **Apunta a otra IP**: casi todas las conexiones de casa cambian de IP cada tanto, y hay que actualizar el registro A. [Cloudflare lo puede hacer solo](#que-el-panel-cree-los-registros).
- **Cloudflare**: el proxy (la nube naranja) no deja pasar Minecraft. Tiene que quedar en gris.
- **No responde desde fuera**: revisa el router y el firewall. Si la IP que muestra tu router no es la misma que la del panel, tu proveedor usa CGNAT y no se pueden abrir puertos: pídele una IP pública o usa un túnel.
- **Funciona para los demás pero no para ti**: algunos routers no dejan usar la IP pública desde la misma red. Entra con la IP local del equipo.

## Qué servicios usa

La IP pública se consulta a ipify.org o a Amazon, y los DNS a Cloudflare o Google. Con el token, los registros se crean con la API de Cloudflare. Para probar la entrada desde fuera, **Comprobar** le pasa el dominio y el puerto a [mcstatus.io](https://mcstatus.io).
