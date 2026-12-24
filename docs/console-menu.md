# El menú de consola

Es lo que se abre al ejecutar el programa sin `serve`. Puede estar abierto a la vez que el [panel web](web-panel.md), pero no sobre la misma instancia: quien la abre primero deja un `instance.lock` en su carpeta y el otro avisa que está en uso. Si el programa que la tenía se cerró de golpe, el bloqueo se ignora solo.

Solo tiene lo básico: crear, actualizar, iniciar y borrar. Los mundos, los backups, las tareas, los jugadores y el buscador de plugins y mods están en el panel.

No pide cuenta: quien tiene acceso a la máquina ya puede todo.

```
==========================================================================================
  BLOCK MACHINE                                                                     v3.2.0
  por chomusuke-png (Zumito)
==========================================================================================

INSTANCIAS
     NOMBRE             MINECRAFT  LOADER    VERSION   RAM  PUERTO  TUNEL
  1) mi_server          1.20.1     paper     133       4GB  25565   playit
  2) survival-hardcore  1.21.1     fabric    0.19.3    6GB  25570   ngrok
  3) puro-vanilla       1.21.8     vanilla   -         4GB  25580   playit

ACCIONES
  C) crear nueva instancia
  U) actualizar loader de una instancia
  D) borrar una instancia
  Q) salir
```

- **Un número** arranca esa instancia.
- **`C`** crea una instancia nueva.
- **`U`** cambia el loader, la versión de Minecraft, la versión del loader, la RAM, el puerto y el túnel de una instancia, sin borrarla.
- **`D`** borra una instancia por completo (mundo, mods, configuración, todo). Pide escribir el nombre exacto; cualquier otra cosa cancela.
- **`Q`** sale del programa.

En todas las preguntas, Enter acepta el valor por defecto, que se muestra entre corchetes: `[por defecto: 4]` si sale de `config.json`, `[actual: 6]` al actualizar. En los menús, la opción que toma Enter se marca al final de su línea (`— recomendado`, `— actual`).

## Crear una instancia

1. Elige `C` y escribe el **nombre** (sin espacios, es el nombre de la carpeta), la **RAM** en GB y el **túnel**: Playit, ngrok, [dominio propio](own-domain.md) o ninguno.
2. Acepta la descarga del servidor y elige el tipo, la versión de Minecraft y la del loader. Las diferencias entre ellos están en [Tipos de servidor](server-types.md).
3. Si tu Java no sirve para esa versión, el programa te ofrece descargar uno de [Adoptium](https://adoptium.net/) o indicar la ruta a otro que ya tengas. Si la descarga falla, vuelve a ese menú.
4. Configura `server.properties`: MOTD, dificultad, tipo de mundo (normal, plano, biomas grandes o amplificado), jugadores máximos, `online-mode` y puerto.
5. Si la instancia usa un [túnel](tunnels.md), se lanza.
6. Acepta el EULA de Mojang, obligatorio para que el servidor arranque.

Con el servidor andando puedes escribir comandos de Minecraft en esa misma terminal (`stop`, `say hola`). `Ctrl+C` guarda el mundo y lo apaga.

## Actualizar una instancia

Primero eliges el loader y después la versión de Minecraft, validada contra las que ese loader soporta. Enter mantiene la actual si el loader la soporta. Si no, hay que escribir otra a propósito, para no cambiar la versión del mundo por accidente.

En el menú de versión del loader, `Mantener la actual` aparece primero y es lo que toma Enter. Solo se ofrece si no cambiaste ni el loader ni la versión de Minecraft.
