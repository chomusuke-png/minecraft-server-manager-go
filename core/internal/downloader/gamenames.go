package downloader

import (
	"strings"
	"sync"
	"time"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/logx"
)

const mojangAssetsURL = "https://resources.download.minecraft.net/"

// gameLanguages son los archivos de idioma del juego que usa cada idioma del
// panel. ingles no tiene, porque ahi el nombre sale del mismo ID
var gameLanguages = map[string]string{"es": "es_mx"}

const (
	// lo que se espera a que bajen antes de seguir sin ellos
	gameNamesWait = 4 * time.Second
	// si fallo, cuanto falta para volver a probar
	gameNamesRetry = 10 * time.Minute
)

// GameNames son los nombres oficiales de bloques, items y mobs. son de Mojang,
// asi que se bajan de sus servidores la primera vez que hacen falta
type GameNames struct {
	mu    sync.Mutex
	books map[string]*nameBook
}

type nameBook struct {
	ready chan struct{}
	// se leen despues de cerrar ready
	names  map[string]string
	failed time.Time
}

// In son los nombres en un idioma del panel, por su clave del juego. es nil si
// no hacen falta o si todavia no se pudieron bajar
func (g *GameNames) In(language string) map[string]string {
	file := gameLanguages[language]
	if file == "" {
		return nil
	}
	book := g.book(language, file)
	select {
	case <-book.ready:
		return book.names
	case <-time.After(gameNamesWait):
		return nil
	}
}

func (g *GameNames) book(language, file string) *nameBook {
	g.mu.Lock()
	defer g.mu.Unlock()
	if book := g.books[language]; book != nil {
		select {
		case <-book.ready:
			if book.failed.IsZero() || time.Since(book.failed) < gameNamesRetry {
				return book
			}
		default:
			return book
		}
	}
	book := &nameBook{ready: make(chan struct{})}
	if g.books == nil {
		g.books = map[string]*nameBook{}
	}
	g.books[language] = book
	go func() {
		defer close(book.ready)
		names, err := fetchGameNames(file)
		if err != nil {
			book.failed = time.Now()
			logx.Warn("No se pudieron bajar los nombres de bloques y mobs: %v", err)
			return
		}
		book.names = names
	}()
	return book
}

// fetchGameNames baja un archivo de idioma de la ultima version del juego
func fetchGameNames(file string) (map[string]string, error) {
	var manifest MojangManifest
	if err := getJSON(mojangManifestURL, &manifest); err != nil {
		return nil, err
	}
	version := manifest.Latest.Release
	address, ok := mojangVersionURL(manifest, version)
	if !ok {
		return nil, i18n.Errorf("la versión %s no figura en el manifest de Mojang", version)
	}
	var details MojangVersionDetails
	if err := getJSON(address, &details); err != nil {
		return nil, err
	}
	var index struct {
		Objects map[string]struct {
			Hash string `json:"hash"`
		} `json:"objects"`
	}
	if err := getJSON(details.AssetIndex.URL, &index); err != nil {
		return nil, err
	}
	hash := index.Objects["minecraft/lang/"+file+".json"].Hash
	if len(hash) < 2 {
		return nil, i18n.Errorf("Mojang no publica el idioma %s", file)
	}
	var names map[string]string
	if err := getJSON(mojangAssetsURL+hash[:2]+"/"+hash, &names); err != nil {
		return nil, err
	}
	return names, nil
}

// GameName es como se llama un ID en names. kinds son los tipos donde buscarlo,
// como "block". si no esta, los del juego se leen del ID: "minecraft:iron_ore"
// pasa a "Iron ore". los de los mods quedan como vienen
func GameName(names map[string]string, id string, kinds ...string) string {
	for _, kind := range kinds {
		if name := names[kind+"."+strings.ReplaceAll(id, ":", ".")]; name != "" {
			return name
		}
	}
	plain, vanilla := strings.CutPrefix(id, "minecraft:")
	if !vanilla || plain == "" {
		return id
	}
	plain = strings.ReplaceAll(plain, "_", " ")
	return strings.ToUpper(plain[:1]) + plain[1:]
}
