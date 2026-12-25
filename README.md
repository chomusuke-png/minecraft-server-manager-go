# Block Machine

[![CI](https://github.com/chomusuke-png/BlockMachineSM/actions/workflows/ci.yml/badge.svg)](https://github.com/chomusuke-png/BlockMachineSM/actions/workflows/ci.yml)

Crea y administra servidores de Minecraft desde un panel web o desde la consola, en Windows y Linux.

- **Instala el servidor por ti**: Paper, Fabric, Quilt, Forge, NeoForge, Arclight o Vanilla, con el Java que necesite cada versión.
- **Panel web**: consola en vivo, jugadores, archivos, ajustes y consumo de todos tus servidores en un solo lugar, también desde el celular.
- **Mundos**: sube el tuyo, crea otros, elige cuál usa cada servidor y cambia sus reglas.
- **Plugins y mods en un clic**, desde Hangar, Modrinth, SpigotMC y CurseForge.
- **Chunky, LuckPerms, spark, BlueMap y el chat de voz** se manejan desde el panel, sin escribir comandos.
- **Juega con amigos sin abrir puertos**, con Playit o ngrok. También con tu propio dominio, que el panel puede configurar y mantener.
- **Se recupera solo**: si el servidor se cae, lo reinicia y te muestra qué pasó.
- **Backups** a mano o automáticos, que solo ocupan lo que cambió y se restauran en un clic.
- **Tareas programadas**: reiniciar, encender, apagar, copiar o mandar comandos a la hora que quieras.
- **Varias cuentas**, con roles y permisos a tu medida, y verificación en dos pasos.
- **Se actualiza desde el panel**, y vuelve a la versión anterior si algo sale mal.
- **A tu gusto**: temas, colores, fuentes y bloques de fondo.
- En español e inglés.

## Empezar

1. Descarga el programa para tu sistema desde [Releases](../../releases) y ponlo en una carpeta vacía. No hace falta instalar Java ni nada más.
2. Abre una terminal en esa carpeta e inicia el panel:

   ```bash
   # Windows
   .\msm-windows-amd64.exe serve

   # Linux
   chmod +x msm-linux-amd64
   ./msm-linux-amd64 serve
   ```

3. Entra a `http://127.0.0.1:8080` y crea tu cuenta con el código que aparece en la terminal.
4. Elige **Nueva instancia** y sigue los pasos.

Los servidores funcionan mientras el panel esté abierto. `Ctrl+C` en la terminal guarda los mundos y los apaga.

¿Prefieres la consola? Ejecuta el programa sin `serve` y usa el [menú](docs/console-menu.md).

> El ejecutable y los comandos se llaman `msm` porque el programa antes era Minecraft Server Manager.

## Documentación

- [El panel web](docs/web-panel.md): qué se puede hacer, mundos, integraciones, usuarios y permisos
- [Acceso remoto](docs/remote-access.md): abrir el panel desde el celular u otro PC
- [El menú de consola](docs/console-menu.md)
- [Tipos de servidor](docs/server-types.md): cuál elegir y qué versiones hay
- [Backups](docs/backups.md): qué guardan, cómo restaurarlos y dónde quedan
- [Túneles](docs/tunnels.md): Playit y ngrok
- [Dominio propio](docs/own-domain.md): entrar con `survival.tudominio.com`
- [Configuración](docs/configuration.md): `config.json` y los archivos que crea el programa
- [Qué hace automáticamente](docs/automation.md): mods de cliente, caídas, Java y actualizaciones
- [Desarrollo](docs/development.md): compilar desde el código fuente
- [Funciones pendientes](docs/pending-features.md)

## Créditos

- Icono: [cubo-de-hierba-minecraft](https://icons8.com/icon/XfjNd4vkhBBy/cubo-de-hierba-minecraft), de [Icons8](https://icons8.com).
- Fuente del panel: [Monocraft](https://github.com/IdreesInc/Monocraft), de Idrees Hassan, bajo la [SIL Open Font License 1.1](web/public/fonts/Monocraft-LICENSE.txt).
- Otras fuentes para elegir, con la misma licencia: [Atkinson Hyperlegible](https://www.brailleinstitute.org/freefont/), del Braille Institute ([texto](web/public/fonts/Atkinson-LICENSE.txt)), [Pixelify Sans](https://github.com/eifetx/Pixelify-Sans), de The Pixelify Sans Project Authors ([texto](web/public/fonts/PixelifySans-LICENSE.txt)), [JetBrains Mono](https://github.com/JetBrains/JetBrainsMono), de JetBrains ([texto](web/public/fonts/JetBrainsMono-LICENSE.txt)), [VT323](https://fonts.google.com/specimen/VT323), de Peter Hull ([texto](web/public/fonts/VT323-LICENSE.txt)).

## Licencia

MIT, ver [LICENSE.md](LICENSE.md).
