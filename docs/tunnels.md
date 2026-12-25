# Túneles

Un túnel deja que otros entren a tu servidor sin que abras puertos en el router. Es opcional y se elige por instancia: Playit, ngrok o ninguno. Si tienes un dominio, puedes [usarlo](own-domain.md) con un túnel o abriendo un puerto.

| | Playit | ngrok |
|---|---|---|
| Cuenta | Se vincula con un link la primera vez | Hace falta un token antes de usarlo |
| Proceso | Uno solo, compartido entre instancias | Uno por instancia |
| Registro | `playit.log`, en la carpeta del programa | `ngrok.log`, en la carpeta de la instancia |

El programa ofrece descargar cualquiera de los dos.

## Playit

[Playit](https://playit.gg) es el recomendado. Al arrancar por primera vez muestra un link para vincularlo a tu cuenta. Después, crea ahí un túnel para Minecraft Java desde [playit.gg](https://playit.gg/account/tunnels).

### Desde el panel

Con el agente ya vinculado, el panel web maneja los túneles de esta máquina. En los Ajustes de cada servidor que use Playit:

- Muestra la **dirección para tus jugadores**. Si ya tenías un túnel hacia el puerto de ese servidor, usa ese.
- **Crear túnel** hace uno de Minecraft Java hacia su puerto. También se puede marcar al crear el servidor.
- Avisa si el túnel está apagado, si lleva a otro puerto o si tu cuenta superó el límite. Los dos primeros se arreglan con un botón.
- Si pones un [dominio propio](own-domain.md), el panel usa la dirección del túnel sin que la pegues.

El [chat de voz](web-panel.md#chat-de-voz) necesita otro túnel, por UDP: se crea desde su ventana, y el panel guarda la dirección en la configuración del plugin.

Los agentes que se vinculan con el link se manejan desde la página de Playit, y con esos el panel puede ver los túneles pero no crearlos ni cambiarlos. En ese caso, en vez del botón muestra los pasos para hacerlo en [playit.gg](https://playit.gg/account/tunnels), con el puerto que va. Después encuentra solo la dirección.

Para esto no hace falta una API Key, que es del plan de pago. El panel usa la clave que el agente recibió al vincularse, la de `playit.toml`: la lee cada vez que la necesita, solo la manda a playit.gg y no la copia ni la muestra. Lo puede usar quien tenga permiso para cambiar el túnel de ese servidor.

El panel nunca borra túneles, porque perderías esa dirección. Al borrar un servidor, su túnel sigue en tu cuenta.

### El agente

El agente se cierra solo cuando cierras la última instancia que lo usaba.

Dónde se ve depende de cómo lo abras:

- **Panel web**: corre de fondo. El link aparece arriba en la lista de servidores, en la instancia y en Ajustes → Conexiones, y desaparece al vincularlo. Ahí también ves cuántos túneles tiene tu cuenta.
- **Menú en Windows**: abre su propia ventana.
- **Menú en Linux**: sale en la misma consola del servidor, filtrado: el link, la confirmación, cuántos túneles hay activos cuando cambia y los errores.

En Linux, si el link se te fue de pantalla:

```bash
grep -o 'https://playit.gg/claim/[^ ]*' playit.log | tail -1
```

## ngrok

Saca tu token de [dashboard.ngrok.com](https://dashboard.ngrok.com/get-started/your-authtoken) y ponlo en Ajustes → Conexiones o en `ngrok_authtoken`, dentro de `config.json`.

La URL pública se imprime en la consola al arrancar y queda en `ngrok.log`.

## Instancias antiguas

El túnel se guarda como `tunnel_provider` en `instance.json`. Las instancias creadas antes de que existiera esa opción no lo tienen y se tratan como Playit.
