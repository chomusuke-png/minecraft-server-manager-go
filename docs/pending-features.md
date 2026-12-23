# Funciones pendientes

## Backups automáticos

Hoy las copias se hacen a mano, y sola únicamente la de antes de restaurar. Falta:

- Una copia automática antes de cambiar la versión del servidor.
- Limpieza: conservar las últimas y poder fijar algunas para que nunca se borren.
- Copias programadas, junto con las [tareas programadas](#tareas-programadas).
- Más adelante, subirlas a la nube.

## Dominio propio

Entrar a cada servidor con un dominio comprado, por ejemplo `survival.tudominio.com`, sin escribir el puerto. Hoy solo se puede exponer con Playit o ngrok.

Cómo funciona: un registro A apunta a la IP pública y un registro SRV por servidor (`_minecraft._tcp.survival`) guarda el puerto.

Por etapas:

1. Opción "Dominio propio" junto a Playit, ngrok y Ninguno. El panel muestra los registros que hay que crear y un botón "Comprobar" revisa el DNS y si el puerto responde desde fuera, lo que necesita un servicio externo.
2. Cloudflare automático: con un token limitado al dominio, el panel crea los registros y actualiza la IP cuando cambia. El proxy de Cloudflare debe quedar apagado.
3. Dominio sobre Playit o ngrok, con el SRV apuntando a la dirección del túnel. La de ngrok puede cambiar al reiniciar, así que habría que actualizarlo en cada arranque.

A tener en cuenta:

- Con CGNAT no se pueden abrir puertos: hace falta una IP pública o un túnel.
- Sin túnel, la IP de la casa queda visible y sin protección contra DDoS.
- Abrir el puerto solo (UPnP) sería opcional, porque muchos routers lo traen apagado.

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
