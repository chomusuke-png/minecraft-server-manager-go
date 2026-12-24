# Desarrollo

Necesitas [Go 1.27+](https://go.dev/dl/) y [Node.js 22.12+](https://nodejs.org/) (el CI usa la versión de `web/.nvmrc`). El código de Go está en `core/` y el panel, en React y TypeScript, en `web/`.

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

`check:locales` revisa que el español y el inglés tengan los mismos textos.

## Publicar una versión

Al subir un tag `v*`, GitHub Actions compila los binarios de Windows y Linux y los deja en un release en borrador, para escribirle las notas a mano.

Los nombres `msm-windows-amd64.exe` y `msm-linux-amd64` no se pueden cambiar: son los que buscan las versiones ya instaladas para actualizarse.

## Icono del ejecutable

Viene de `core/cmd/rsrc_windows_amd64.syso`, que está en el repo y Go enlaza solo. Si cambias el icono en `core/winres/`, regenéralo desde `core/`:

```bash
go install github.com/tc-hib/go-winres@latest
go-winres make --arch amd64 --in winres/winres.json --out cmd/rsrc
```
