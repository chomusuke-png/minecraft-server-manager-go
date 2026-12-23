# Funciones pendientes

## Backups automáticos

Hoy las copias se hacen a mano, y sola únicamente la de antes de restaurar. Falta:

- Una copia automática antes de cambiar la versión del servidor.
- Limpieza: conservar las últimas y poder fijar algunas para que nunca se borren.
- Copias programadas, junto con las [tareas programadas](#tareas-programadas).
- Más adelante, subirlas a la nube.

## Dominio propio, lo que falta

Ya se puede [usar un dominio propio](own-domain.md) creando los registros a mano. Quedan:

1. Cloudflare automático: con un token limitado al dominio, el panel crea los registros y actualiza la IP cuando cambia. El proxy de Cloudflare debe quedar apagado.
2. Dominio sobre Playit o ngrok, con el SRV apuntando a la dirección del túnel. La de ngrok puede cambiar al reiniciar, así que habría que actualizarlo en cada arranque.
3. Abrir el puerto solo (UPnP), opcional porque muchos routers lo traen apagado.

## Buscador de mods

La pestaña Complementos ya busca plugins en Hangar, Modrinth y SpigotMC. Falta lo mismo para mods, que se puede hacer sobre lo que ya hay para Modrinth.

- Mostrar solo lo compatible con la versión y el loader de la instancia.
- Instalar en un clic, junto con las dependencias obligatorias.

## Tareas programadas

Que cada servidor haga cosas solo, a una hora o cada cierto tiempo:

- Reiniciar, con aviso previo en el chat.
- Encender y apagar.
- Mandar un comando a la consola.

Solo corren mientras `msm serve` está abierto. También servirían para los backups.
