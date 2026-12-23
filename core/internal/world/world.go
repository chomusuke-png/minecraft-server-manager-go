// Package world lee datos del mundo de un servidor desde sus archivos
package world

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"minecraft-manager/internal/properties"
)

const (
	ticksPerDay    = 24000
	ticksPerSecond = 20
)

// estos archivos pesan unos pocos KB; el limite es por si no son lo que parecen
const maxFile = 32 << 20

// Dir es la carpeta del mundo principal de la instancia
func Dir(instanceDir string) string {
	name, _ := properties.Value(instanceDir, "level-name")
	if name = strings.TrimSpace(name); name == "" {
		name = "world"
	}
	return filepath.Join(instanceDir, name)
}

// Info es lo que dice el mundo de si mismo, segun lo ultimo que guardo el
// servidor, que lo hace cada pocos minutos. falta lo que no se sabe
type Info struct {
	// Days son los dias que pasaron, como los cuenta F3
	Days *int64 `json:"days"`
	// Played son los segundos que el mundo estuvo corriendo. dormir adelanta
	// los dias pero no esto
	Played *int64 `json:"played"`
	// Difficulty es peaceful, easy, normal o hard
	Difficulty string `json:"difficulty,omitempty"`
	Hardcore   bool   `json:"hardcore"`
	// Seed va como texto porque no entra en un numero de JavaScript
	Seed string `json:"seed,omitempty"`
}

var difficulties = []string{"peaceful", "easy", "normal", "hard"}

// Read lee los datos del mundo principal. si todavia no hay mundo, no trae nada
func Read(instanceDir string) (Info, error) {
	dir := Dir(instanceDir)
	var info Info
	level, err := readFile(filepath.Join(dir, "level.dat"),
		"Data/Time", "Data/DayTime",
		"Data/Difficulty", "Data/hardcore",
		"Data/difficulty_settings/difficulty", "Data/difficulty_settings/hardcore",
		"Data/WorldGenSettings/seed", "Data/RandomSeed")
	if err != nil || len(level) == 0 {
		return info, err
	}
	// desde Minecraft 26.1 la hora y la semilla van en archivos aparte
	clocks, err := readFile(filepath.Join(dir, "data", "minecraft", "world_clocks.dat"), "data/minecraft:overworld/total_ticks")
	if err != nil {
		return info, err
	}
	generation, err := readFile(filepath.Join(dir, "data", "minecraft", "world_gen_settings.dat"), "data/seed")
	if err != nil {
		return info, err
	}

	if ticks, ok := firstNumber(clocks["data/minecraft:overworld/total_ticks"], level["Data/DayTime"]); ok {
		days := ticks / ticksPerDay
		info.Days = &days
	}
	if ticks, ok := firstNumber(level["Data/Time"]); ok {
		seconds := ticks / ticksPerSecond
		info.Played = &seconds
	}
	if name, ok := level["Data/difficulty_settings/difficulty"].(string); ok {
		info.Difficulty = name
	} else if index, ok := firstNumber(level["Data/Difficulty"]); ok && index >= 0 && index < int64(len(difficulties)) {
		info.Difficulty = difficulties[index]
	}
	hardcore, _ := firstNumber(level["Data/difficulty_settings/hardcore"], level["Data/hardcore"])
	info.Hardcore = hardcore != 0
	// hasta 1.15 la semilla era RandomSeed
	if seed, ok := firstNumber(generation["data/seed"], level["Data/WorldGenSettings/seed"], level["Data/RandomSeed"]); ok {
		info.Seed = strconv.FormatInt(seed, 10)
	}
	return info, nil
}

func firstNumber(values ...any) (int64, bool) {
	for _, value := range values {
		if number, ok := value.(int64); ok {
			return number, true
		}
	}
	return 0, false
}

// readFile lee los valores pedidos. si el archivo no existe, no trae ninguno
func readFile(path string, wanted ...string) (map[string]any, error) {
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// se lee de una vez: en Windows el servidor no puede reemplazarlo mientras
	// este abierto
	data, err := io.ReadAll(io.LimitReader(file, maxFile))
	file.Close()
	if err != nil {
		return nil, err
	}
	unzipped, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return readValues(io.LimitReader(unzipped, maxFile), wanted)
}
