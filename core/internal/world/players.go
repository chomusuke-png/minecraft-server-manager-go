package world

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const vanilla = "minecraft:"

// cuantos se muestran de cada grupo
const topCounts = 5

// ErrUnknownPlayer es que no hay estadisticas de ese jugador
var ErrUnknownPlayer = errors.New("no hay estadisticas de ese jugador")

var playerID = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// Player es alguien que entro al mundo, segun las estadisticas que guarda el
// juego
type Player struct {
	ID string `json:"uuid"`
	// Name esta vacio si el servidor ya no recuerda de quien es
	Name string `json:"name"`
	// LastSeen es cuando se guardaron sus estadisticas por ultima vez
	LastSeen time.Time `json:"lastSeen"`
	// PlayTime va en segundos
	PlayTime    int64 `json:"playTime"`
	Deaths      int64 `json:"deaths"`
	MobKills    int64 `json:"mobKills"`
	PlayerKills int64 `json:"playerKills"`
}

// Count es cuantas veces hizo algo con un bloque, un item o un mob
type Count struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

// PlayerStats es la ficha entera de un jugador
type PlayerStats struct {
	Player
	// Counters son los contadores generales del juego, como "jump", con los
	// valores tal como los guarda
	Counters map[string]int64 `json:"counters"`
	// Top son los que mas repitio de cada grupo, como "mined" o "killed_by"
	Top map[string][]Count `json:"top"`
}

var topGroups = []string{"mined", "crafted", "used", "broken", "killed", "killed_by"}

// playerDirs son las carpetas donde puede estar un dato de los jugadores. desde
// Minecraft 26.1 van todas en players
func playerDirs(instanceDir, before, after string) []string {
	dir := Dir(instanceDir)
	return []string{filepath.Join(dir, "players", after), filepath.Join(dir, before)}
}

// Players son todos los que entraron alguna vez al mundo principal
func Players(instanceDir string) ([]Player, error) {
	names := KnownNames(instanceDir)
	players := []Player{}
	seen := map[string]bool{}
	for _, dir := range playerDirs(instanceDir, "stats", "stats") {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			id, isJSON := strings.CutSuffix(entry.Name(), ".json")
			if !isJSON || !playerID.MatchString(id) || seen[id] {
				continue
			}
			// uno que se este escribiendo o este roto no esconde a los demas
			stats, err := readStats(filepath.Join(dir, entry.Name()))
			if err != nil {
				continue
			}
			stats.ID, stats.Name = id, nameOf(instanceDir, id, names)
			seen[id] = true
			players = append(players, stats.Player)
		}
	}
	return players, nil
}

// StatsOf es la ficha de un jugador, o ErrUnknownPlayer si nunca entro
func StatsOf(instanceDir, id string) (PlayerStats, error) {
	if !playerID.MatchString(id) {
		return PlayerStats{}, ErrUnknownPlayer
	}
	for _, dir := range playerDirs(instanceDir, "stats", "stats") {
		stats, err := readStats(filepath.Join(dir, id+".json"))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return PlayerStats{}, err
		}
		stats.ID, stats.Name = id, nameOf(instanceDir, id, KnownNames(instanceDir))
		return stats, nil
	}
	return PlayerStats{}, ErrUnknownPlayer
}

func readStats(path string) (PlayerStats, error) {
	file, err := os.Open(path)
	if err != nil {
		return PlayerStats{}, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return PlayerStats{}, err
	}
	data, err := io.ReadAll(io.LimitReader(file, maxFile))
	file.Close()
	if err != nil {
		return PlayerStats{}, err
	}
	var saved struct {
		Stats map[string]map[string]int64 `json:"stats"`
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		return PlayerStats{}, err
	}

	stats := PlayerStats{Counters: map[string]int64{}, Top: map[string][]Count{}}
	for id, value := range saved.Stats[vanilla+"custom"] {
		// los mods suman los suyos, que no se sabe que cuentan
		if name, ok := strings.CutPrefix(id, vanilla); ok {
			stats.Counters[name] = value
		}
	}
	for _, group := range topGroups {
		stats.Top[group] = top(saved.Stats[vanilla+group])
	}
	ticks, ok := stats.Counters["play_time"]
	if !ok {
		// asi se llamaba hasta 1.16, aunque tambien eran ticks
		ticks = stats.Counters["play_one_minute"]
	}
	stats.PlayTime = ticks / ticksPerSecond
	stats.Deaths = stats.Counters["deaths"]
	stats.MobKills = stats.Counters["mob_kills"]
	stats.PlayerKills = stats.Counters["player_kills"]
	stats.LastSeen = info.ModTime()
	return stats, nil
}

func top(counts map[string]int64) []Count {
	out := make([]Count, 0, len(counts))
	for id, count := range counts {
		if count > 0 {
			out = append(out, Count{ID: id, Count: count})
		}
	}
	slices.SortFunc(out, func(a, b Count) int {
		if a.Count != b.Count {
			if a.Count > b.Count {
				return -1
			}
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out[:min(len(out), topCounts)]
}

// KnownNames son los nombres que el servidor tiene anotados para cada UUID. el
// primero manda: usercache.json es el que se actualiza al entrar
func KnownNames(instanceDir string) map[string]string {
	names := map[string]string{}
	for _, file := range []string{"usercache.json", "whitelist.json", "ops.json", "banned-players.json"} {
		data, err := os.ReadFile(filepath.Join(instanceDir, file))
		if err != nil {
			continue
		}
		var entries []struct {
			ID   string `json:"uuid"`
			Name string `json:"name"`
		}
		if json.Unmarshal(data, &entries) != nil {
			continue
		}
		for _, entry := range entries {
			if id := strings.ToLower(entry.ID); names[id] == "" {
				names[id] = entry.Name
			}
		}
	}
	return names
}

// nameOf busca primero en las listas y despues en los datos del jugador, donde
// los servidores con plugins anotan su ultimo nombre
func nameOf(instanceDir, id string, names map[string]string) string {
	if name := names[id]; name != "" {
		return name
	}
	const key = "bukkit/lastKnownName"
	for _, dir := range playerDirs(instanceDir, "playerdata", "data") {
		values, err := readFile(filepath.Join(dir, id+".dat"), key)
		if name, ok := values[key].(string); err == nil && ok {
			return name
		}
	}
	return ""
}
