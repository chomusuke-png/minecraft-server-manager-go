# Dominio propio

Para que se entre a tu servidor con `survival.tudominio.com`, sin escribir el puerto. Necesitas un dominio comprado y poder abrir un puerto en tu router. Si no puedes, usa un [túnel](tunnels.md).

**Tu IP queda a la vista** de quien conozca el dominio, y sin protección contra ataques. Con un túnel no pasa.

## Cómo se hace

1. Al crear la instancia, elige **Dominio propio** como túnel: el asistente suma un paso para escribirlo. En una que ya existe, está en Ajustes, con el servidor detenido.
2. El panel muestra los registros DNS que hay que crear en el sitio donde lo compraste:
   - Un registro **A** con tu IP pública.
   - Un registro **SRV** con el puerto, solo si no es el 25565.
3. Abre ese puerto (TCP) en el router, hacia el equipo del servidor, y permítelo en el firewall.
4. Inicia el servidor y toca **Comprobar**. Revisa los dos registros y si se puede entrar desde fuera.

Cada servidor puede tener su propio nombre, como `survival.` y `creativo.`, mientras usen puertos distintos.

## Si no funciona

- **El registro no se encuentra**: los nuevos pueden tardar de unos minutos a unas horas.
- **Apunta a otra IP**: casi todas las conexiones de casa cambian de IP cada tanto, y hay que actualizar el registro A.
- **Cloudflare**: el proxy (la nube naranja) no deja pasar Minecraft. Tiene que quedar en gris.
- **No responde desde fuera**: revisa el router y el firewall. Si la IP que muestra tu router no es la misma que la del panel, tu proveedor usa CGNAT y no se pueden abrir puertos: pídele una IP pública o usa un túnel.
- **Funciona para los demás pero no para ti**: algunos routers no dejan usar la IP pública desde la misma red. Entra con la IP local del equipo.

## Qué servicios usa

La IP pública se consulta a ipify.org o a Amazon, y los DNS a Cloudflare o Google. Para probar la entrada desde fuera, **Comprobar** le pasa el dominio y el puerto a [mcstatus.io](https://mcstatus.io).
