package world

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

const (
	steve = "11111111-1111-4111-8111-111111111111"
	alex  = "22222222-2222-4222-8222-222222222222"
	other = "33333333-3333-4333-8333-333333333333"
)

func save(t *testing.T, content string, path ...string) string {
	t.Helper()
	file := filepath.Join(path...)
	os.MkdirAll(filepath.Dir(file), 0755)
	if err := os.WriteFile(file, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestPlayers(t *testing.T) {
	dir := t.TempDir()
	if players, err := Players(dir); err != nil || players == nil || len(players) != 0 {
		t.Fatalf("sin mundo: %v %v", players, err)
	}

	file := save(t, `{"stats": {
		"minecraft:custom": {"minecraft:play_time": 1200, "minecraft:deaths": 3, "minecraft:mob_kills": 7, "minecraft:player_kills": 1, "create:algo": 5},
		"minecraft:mined": {"minecraft:a": 1, "minecraft:b": 9, "minecraft:c": 2, "minecraft:d": 2, "minecraft:e": 3, "create:cogwheel": 4, "minecraft:cero": 0},
		"minecraft:killed_by": {"minecraft:zombie": 2}
	}, "DataVersion": 3955}`, dir, "world", "stats", steve+".json")
	seen := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	os.Chtimes(file, seen, seen)
	// 1.16 llamaba distinto al tiempo jugado
	save(t, `{"stats": {"minecraft:custom": {"minecraft:play_one_minute": 40}}}`, dir, "world", "stats", alex+".json")
	save(t, `{}`, dir, "world", "stats", other+".json")
	save(t, `{"sta`, dir, "world", "stats", "44444444-4444-4444-8444-444444444444.json")
	save(t, `{}`, dir, "world", "stats", "notas.json")

	save(t, `[{"uuid": "`+steve+`", "name": "Steve"}]`, dir, "usercache.json")
	save(t, `[{"uuid": "`+steve+`", "name": "Viejo"}]`, dir, "whitelist.json")
	write(t, filepath.Join(dir, "world", "playerdata", alex+".dat"), compound("",
		long("x", 1), compound("bukkit", tag(tagString, "lastKnownName", 0, 4, 'A', 'l', 'e', 'x'))))

	players, err := Players(dir)
	if err != nil || len(players) != 3 {
		t.Fatalf("got %+v %v", players, err)
	}
	first := players[0]
	if first.ID != steve || first.Name != "Steve" || first.PlayTime != 60 || first.Deaths != 3 || first.MobKills != 7 || first.PlayerKills != 1 || !first.LastSeen.Equal(seen) {
		t.Errorf("got %+v", first)
	}
	if players[1].Name != "Alex" || players[1].PlayTime != 2 || players[2].Name != "" {
		t.Errorf("got %+v", players[1:])
	}

	stats, err := StatsOf(dir, steve)
	if err != nil || stats.Name != "Steve" || stats.Counters["deaths"] != 3 || len(stats.Counters) != 4 {
		t.Errorf("got %+v %v", stats, err)
	}
	mined := []Count{{ID: "minecraft:b", Count: 9}, {ID: "create:cogwheel", Count: 4}, {ID: "minecraft:e", Count: 3}, {ID: "minecraft:c", Count: 2}, {ID: "minecraft:d", Count: 2}}
	if !slices.Equal(stats.Top["mined"], mined) || len(stats.Top["killed_by"]) != 1 || stats.Top["used"] == nil {
		t.Errorf("got %+v", stats.Top)
	}

	for _, id := range []string{"55555555-5555-4555-8555-555555555555", "notas", "../stats/" + steve, ""} {
		if _, err := StatsOf(dir, id); !errors.Is(err, ErrUnknownPlayer) {
			t.Errorf("%q: %v", id, err)
		}
	}

	// 26.1 en adelante van en players
	save(t, `{"stats": {"minecraft:custom": {"minecraft:play_time": 6000}}}`, dir, "world", "players", "stats", steve+".json")
	if players, _ := Players(dir); len(players) != 3 || players[0].PlayTime != 300 {
		t.Errorf("got %+v", players)
	}
}
