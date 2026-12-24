package web

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// el build del frontend (npm run build en web/) queda en dist/app. el
// .gitkeep deja compilar sin haberlo generado: ahi se muestra un aviso
//
//go:embed all:dist
var distFS embed.FS

// contentSecurityPolicy solo deja cargar lo propio del panel, y los iconos
// de los plugins y mods, que estan en sus sitios. los estilos
// inline los usa React en los atributos style
const contentSecurityPolicy = "default-src 'self'; img-src 'self' data: https://hangarcdn.papermc.io/avatars/ https://cdn.modrinth.com/data/ https://media.forgecdn.net/; style-src 'self' 'unsafe-inline'; " +
	"font-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"

// loadFrontend se reemplaza en los tests por un sistema de archivos en memoria
var loadFrontend = frontend

func frontend() (fs.FS, bool) {
	app, err := fs.Sub(distFS, "dist/app")
	if err != nil {
		return nil, false
	}
	if _, err := fs.Stat(app, "index.html"); err != nil {
		return nil, false
	}
	return app, true
}

// handleFrontend sirve el panel. una ruta que no es un archivo (como
// /instances/mi_server) devuelve index.html para que la resuelva React
func (s *Server) handleFrontend(w http.ResponseWriter, r *http.Request) {
	app, ok := loadFrontend()
	if !ok {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("Block Machine " + s.version + "\n" +
			"Este binario se compiló sin el panel. Genera el frontend con \"npm run build\" en web/ y vuelve a compilar.\n"))
		return
	}

	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	if info, err := fs.Stat(app, name); err != nil || info.IsDir() {
		if path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		name = "index.html"
	}

	header := w.Header()
	if name == "index.html" {
		header.Set("Cache-Control", "no-cache")
		header.Set("Content-Security-Policy", contentSecurityPolicy)
	} else if strings.HasPrefix(name, "assets/") {
		// Vite les pone un hash al nombre: si cambian, cambia la URL
		header.Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	http.ServeFileFS(w, r, app, name)
}
