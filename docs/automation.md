# Qué hace automáticamente

## Mods de cliente

Un mod exclusivo de cliente puede impedir que el servidor arranque. Antes de cada arranque se revisa `mods/` y los que se declaran de cliente se desactivan (`.jar` → `.jar.disabled`). Se reconocen así:

| Loader | Marca |
|---|---|
| Fabric | `environment` en `fabric.mod.json` |
| Quilt | `minecraft.environment` en `quilt.mod.json`; los mods de Fabric se leen como en Fabric |
| Forge y NeoForge | En `mods.toml` o `neoforge.mods.toml`: `clientSideOnly=true`, o el mod declarado como su propia dependencia con `side="CLIENT"`, la convención de herramientas como ServerPackCreator |

Para corregirlo a mano hay dos listas en la carpeta de la instancia, con un `.jar` por línea, con o sin extensión y sin importar mayúsculas:

- `mods_whitelist.txt`: nunca se desactivan.
- `mods_blacklist.txt`: siempre se desactivan.

Si un mod está en las dos, gana la whitelist.

### Los que no lo declaran

Solo desde el panel. Si el servidor se cae al arrancar porque un mod pide clases que solo existen en el cliente, se busca cuál fue en el informe y en la consola, se desactiva y se vuelve a intentar.

No se toca, y el aviso de caída lo muestra con un botón para desactivarlo, si:

- hay dudas de cuál fue;
- otro mod lo necesita;
- está en `mods_whitelist.txt`;
- el servidor pudo haber encendido antes con él, porque sacar un mod que agrega bloques los borra del mundo.

## Caídas

Si el servidor se cae, se reinicia solo a los 10 segundos. En el menú se cancela con `Ctrl+C`. Si fue por la versión de Java, el programa te ofrece conseguir una compatible.

En el panel, además:

- Si se cae 5 veces en 10 minutos deja de intentarlo hasta que lo inicies a mano.
- Mientras siga caído sale un aviso rojo con la hora, el motivo y el informe de Minecraft o el final de la consola. Si se recuperó solo, el aviso es amarillo y se puede cerrar.
- El aviso sigue aunque reinicies el panel, hasta que inicies el servidor a mano.

## Java

Si el Java de la instancia ya no existe o no es compatible con la versión, el programa te ofrece conseguir uno antes de arrancar. Si es incompatible y prefieres no cambiarlo, el menú arranca igual con el que tienes.

## Recuperar instancias Forge y NeoForge

Desde Forge 1.17, y en todo NeoForge, el instalador no deja un `server.jar`: el comando de arranque se guarda en `instance.json`. Si ese archivo se pierde, al arrancar desde el menú se busca la instalación en el `run.bat` o `run.sh` y, si no hay, en `libraries/`. El programa muestra lo que encontró y pregunta si reconstruirlo.

Se recuperan el loader, las versiones y el comando de arranque. Si hay más de una versión instalada y ningún script que diga cuál es la actual, no adivina y ofrece reinstalar.

## Actualizaciones del programa

Al arrancar se busca una versión nueva en los [Releases](https://github.com/chomusuke-png/BlockMachineSM/releases). El menú pregunta antes de instalarla: descarga el binario, comprueba su checksum y reemplaza el actual, que queda al lado como `.old`. Después hay que reiniciar el programa. El panel solo avisa.

Se apaga con `disable_update_check`. Una build compilada a mano sin versión nunca busca actualizaciones.
