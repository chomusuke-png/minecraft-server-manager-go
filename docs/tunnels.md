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
