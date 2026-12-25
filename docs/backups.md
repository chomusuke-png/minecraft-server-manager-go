# Backups

Se hacen desde **Backups**, en el menú de cada servidor del panel web. El menú de consola no los tiene.

Los guarda [restic](https://restic.net), que el panel descarga solo la primera vez (unos 14 MB). Todo queda en tu equipo: no hace falta cuenta ni internet después de eso.

## Qué guarda una copia

- Los mundos, la configuración, los datos de los plugins, y los mods.
- La lista de plugins y mods, con su versión y su checksum.
- Los `.jar` que el panel no podría volver a bajar iguales: los mods, los plugins de SpigotMC y los que subiste a mano. Los que instalaste de Hangar o Modrinth desde el buscador van solo en la lista y se bajan de nuevo al restaurar.

Van todos los [mundos](web-panel.md#mundos), también los que no están en uso. Si solo quieres guardar uno, lo puedes descargar suelto.

No guarda lo que se vuelve a instalar, como el servidor y sus librerías, ni los registros. Tampoco el mapa de BlueMap, que puede pesar varios GB y se vuelve a dibujar solo: si después de restaurar muestra algo viejo, bórralo y rehazlo desde su ventana.

Los archivos que no cambiaron entre una copia y otra se guardan una sola vez. Por eso cada copia muestra lo que pesa y lo que realmente sumó.

## Con el servidor andando

El panel le pide a Minecraft que guarde el mundo y deje de escribirlo mientras copia, y después lo reactiva. Si el servidor se detiene en el medio, la copia se descarta.

En Windows, algunos plugins bloquean su base de datos mientras corren, como LuckPerms con la que trae por defecto. Esos archivos no se pueden leer: la copia se marca como incompleta, dice cuáles faltan y el panel te avisa. Si es una programada a la que siempre le falta lo mismo, avisa solo la primera vez. Para incluirlos, hazla con el servidor detenido.

## Copias automáticas

- **Programadas**: a una hora o cada cierto tiempo, desde [Tareas](web-panel.md#tareas-programadas). Con el servidor detenido solo se hacen si cambió algo desde la última.
- **Antes de cambiar el servidor**: al instalar otra versión u otro loader. Si la copia falla o queda incompleta, no se cambia nada. Se puede desmarcar en los Ajustes del servidor, al cambiar la versión.
- **Antes de restaurar** otra. Si no se puede leer algún archivo, no se restaura nada, porque ese archivo se perdería.

De cada tipo se conservan las últimas 10; en Backups se elige otra cantidad, o que se queden todas. Las incompletas se cuentan aparte, para que no desplacen a las completas. Las que sobran se borran al hacer una nueva. Las que hiciste a mano nunca se borran solas, y tampoco las que fijes con la estrella.

## Restaurar

Pide el servidor detenido. La instancia vuelve a como estaba en la copia y lo que cambió después se pierde, pero antes se hace otra copia automática por si te arrepientes.

- Si la copia es de otra versión del servidor, también se instala esa versión.
- Si un plugin de Hangar o Modrinth ya no se puede bajar, no se cambia nada y el panel te pregunta si seguir sin él.
- Si la copia era incompleta, los archivos que le faltaban se dejan como están.

Al borrar una instancia sus copias se conservan. Para recuperarla, crea otra con el mismo nombre y restaura una desde Backups.

## Verificar

Un disco que falla puede dañar una copia sin que se note en la lista. Por eso el panel vuelve a leer lo guardado: después de hacer una copia, como mucho una vez al día, revisa una parte de hasta 2 GB, y cada vez le toca a otra. **Verificar copias** lo revisa todo de una vez. Mientras revisa no se puede encender ni reiniciar ese servidor, pero si ya está andando sigue normal.

Si encuentra datos dañados, avisa y deja de borrar copias viejas. Las nuevas también pueden quedar mal, porque reutilizan lo que ya estaba guardado. Para seguir:

1. Revisa el disco. Si está fallando, elige una carpeta en otro.
2. Si sigues en la misma carpeta, cambia el nombre de `backups/mi_server/restic`, por ejemplo a `restic-danado`, y borra `backups/mi_server/check.json`. La próxima copia empieza de cero y las anteriores quedan guardadas ahí.
3. Para rescatar lo que se pueda de las anteriores, sigue la [guía de restic](https://restic.readthedocs.io/en/stable/077_troubleshooting.html).

## Dónde quedan

En `backups/`, al lado del programa, o en la carpeta que elijas en Ajustes → Programa. Mejor en otro disco: en el mismo no te salvan si ese disco falla. Al cambiarla, las copias que ya hiciste quedan en la anterior.

No van cifradas ni tienen clave. También se pueden abrir con restic sin el panel:

```bash
restic -r backups/mi_server/restic --insecure-no-password snapshots
```
