# Desarrollo

Necesitas [Go 1.27.5+](https://go.dev/dl/) y [Node.js 22.12+](https://nodejs.org/) (el CI usa la versión de `web/.nvmrc`). El código de Go está en `core/` y el panel, en React y TypeScript, en `web/`.

## Compilar

Primero el panel, porque Go lo embebe en el ejecutable. Queda en `core/internal/web/dist/app/`, que no se sube al repo:

```bash
cd web
npm ci
npm run build
```

Sin este paso el ejecutable compila igual, pero `msm serve` muestra un aviso en vez del panel.

Después Go, desde `core/`:

```bash
cd core

# Windows
GOOS=windows GOARCH=amd64 go build -o ../builds/msm-windows-amd64.exe ./cmd

# Linux
GOOS=linux GOARCH=amd64 go build -o ../builds/msm-linux-amd64 ./cmd
```

Los comandos son para bash. Si compilas para tu propio sistema, `GOOS` y `GOARCH` sobran.

Una build así queda como `dev` y nunca se actualiza sola. Para darle versión:

```bash
go build -ldflags "-X main.version=vx.x.x" -o ../builds/msm-windows-amd64.exe ./cmd
```

## Trabajar en el panel

Deja `msm serve` corriendo en el puerto 8080 y en otra terminal corre `npm run dev` dentro de `web/`. Vite recarga los cambios al instante y le pasa las llamadas a `/api` al panel.

### Iconos

Los íconos propios están todos en `web/src/assets/icons.png`, un atlas de 54×54 con celdas de 9×9 puntos. Se puede editar con cualquier programa de pixel art: blanco sobre transparente, porque el color lo pone el panel.

Los dibujos de cada tipo de servidor están aparte, en `loaders.png`: son de 16×16 y a color, y sus nombres van en `LoaderIcon.tsx`.

Para sumar uno al primero, dibújalo en la siguiente celda libre y agrega su nombre a la lista de `web/src/components/PixelIcon.tsx`, en el mismo orden. Si se llena, agranda el atlas a 63×63, reacomoda las celdas y cambia `perSide`.

### El menú de un servidor

Sus secciones, el grupo donde va cada una y los permisos que piden están en `web/src/serverSections.ts`. De ahí salen el menú lateral y el del celular.

### La fuente de la mesa de encantamientos

Sus letras están dibujadas punto por punto en `web/scripts/galactic-font.mjs`. Después de cambiar alguna, `node scripts/galactic-font.mjs` vuelve a generar `public/fonts/Galactic.ttf`.

### Integraciones

Las ventanas que manejan un plugin o un mod, como Chunky, van cada una en dos carpetas con su mismo ID:

| Carpeta | Qué lleva |
|---|---|
| `core/internal/integration/<id>/` | Lo que habla con el servidor: detectar el plugin, sus datos, sus acciones y sus errores. Implementa `integration.Integration`. |
| `web/src/integrations/<id>/` | Su ventana y sus estilos. Exporta un `Integration` de `types.ts`, que también puede sumar una notificación y etiquetas en Jugadores, el estado de cada mundo en Mundos o una sección propia en el menú del servidor. |

Cada una tiene además su `locales/es.json` y su `locales/en.json`, con claves que empiezan con el ID. En la web son obligatorias `<id>.title` y `<id>.about`.

Afuera de esas carpetas solo hay que agregarla a dos listas: `newIntegrations` en `core/internal/web/integrations.go` e `integrations` en `web/src/integrations/index.ts`. Lo más fácil es partir copiando la de spark.

Una sección es para lo que se mira seguido o necesita espacio, como el mapa de BlueMap; el resto va en la ventana. En la web se declara con `Tab`, y su nombre va en `<id>.tab`. En el servidor hay que implementar también `integration.Page`. La ve quien puede ver los jugadores, así que no debe cambiar nada en el servidor.

Si la sección muestra una página que sirve el plugin, se pide su dirección con `api.openIntegrationTab` y se pone en un `<iframe sandbox="allow-scripts">`. El panel la trae desde `127.0.0.1` y la deja aislada, sin acceso a la sesión: ver `embed.go`.

Para mostrar algo en cada [mundo](web-panel.md#mundos), como el avance de Chunky, se declara `worldTools` en la web: recibe cada mundo y devuelve sus textos y si va el botón que abre la ventana. Si el plugin guarda datos de cada mundo por su nombre, en el servidor se implementa `integration.Worlds`, que avisa cuando uno se usa, se renombra o se borra.

Si el plugin necesita que entren desde internet por otro puerto, como el del chat de voz, se implementa `integration.Ports` con el número y si es TCP o UDP. Cuando el servidor tiene marcado abrir el puerto en el router, el panel abre también esos. No es para lo que se ve desde el panel: un puerto abierto lo usa cualquiera, sin cuenta.

Lo que comparten varias va en una carpeta aparte de cada lado, como `voice`, que usan Simple Voice Chat y Plasmo Voice. No es una integración: no tiene `index.ts` ni va en las listas.

## Antes de subir cambios

En `core/`:

```bash
gofmt -l .
go vet ./...
go test ./...
```

En `web/`:

```bash
npm run check:locales
npm run lint
npm run build
```

`check:locales` revisa que el español y el inglés tengan los mismos textos, también los de cada integración.

### Probar una actualización

La dirección donde se buscan las versiones se puede cambiar al compilar, para probar contra un servidor propio que conteste como la API de GitHub:

```bash
go build -ldflags "-X main.version=v0.0.1 -X minecraft-manager/internal/selfupdate.releasesAPI=http://127.0.0.1:9100/latest" -o msm ./cmd
```

## Publicar una versión

Al subir un tag `v*`, GitHub Actions compila los binarios de Windows y Linux y los deja en un release en borrador, para escribirle las notas a mano.

Los nombres `msm-windows-amd64.exe` y `msm-linux-amd64` no se pueden cambiar: son los que buscan las versiones ya instaladas para actualizarse.

## Icono del ejecutable

Viene de `core/cmd/rsrc_windows_amd64.syso`, que está en el repo y Go enlaza solo. Si cambias el icono en `core/winres/`, regenéralo desde `core/`:

```bash
go install github.com/tc-hib/go-winres@latest
go-winres make --arch amd64 --in winres/winres.json --out cmd/rsrc
```
