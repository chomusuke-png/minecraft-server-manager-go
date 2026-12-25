package world

import (
	"fmt"
	"path/filepath"
	"testing"
)

func text(name, value string) []byte {
	return tag(tagString, name, append([]byte{0, byte(len(value))}, value...)...)
}

func number(name string, value byte) []byte { return tag(tagInt, name, 0, 0, 0, value) }

func checkRules(t *testing.T, dir string, apart bool, want string) {
	t.Helper()
	rules, err := Rules(dir, apart)
	if got := fmt.Sprint(rules); err != nil || got != want {
		t.Errorf("got %s %v, want %s", got, err, want)
	}
}

func TestRulesInLevel(t *testing.T) {
	dir := t.TempDir()
	checkRules(t, dir, true, "[]")

	level := func(folder, keep string) {
		write(t, filepath.Join(dir, folder, "level.dat"), compound("", compound("Data",
			long("Time", 1),
			compound("GameRules", text("randomTickSpeed", "3"), text("keepInventory", keep), text("gameLoopFunction", "")),
		)))
	}
	level("world", "true")
	level("world_nether", "false")
	checkRules(t, dir, true, "[{keepInventory true true} {randomTickSpeed 3 false}]")
	checkRules(t, dir, false, "[{keepInventory true false} {randomTickSpeed 3 false}]")

	write(t, filepath.Join(dir, "world", "level.dat"), compound("", compound("Data",
		compound("game_rules", tag(tagByte, "minecraft:raids", 1), number("minecraft:random_tick_speed", 1)),
	)))
	checkRules(t, dir, true, "[{minecraft:raids true false} {minecraft:random_tick_speed 1 false}]")
}

func TestRulesInTheirOwnFile(t *testing.T) {
	dir := t.TempDir()
	put := func(keep byte, path ...string) {
		path = append(append([]string{dir, "world"}, path...), "data", "minecraft", "game_rules.dat")
		write(t, filepath.Join(path...), compound("", compound("data", tag(tagByte, "minecraft:keep_inventory", keep)), number("DataVersion", 1)))
	}
	put(1)
	checkRules(t, dir, false, "[{minecraft:keep_inventory true false}]")
	checkRules(t, dir, true, "[{minecraft:keep_inventory true false}]")

	put(0, "dimensions", "minecraft", "overworld")
	put(1, "dimensions", "minecraft", "the_end")
	checkRules(t, dir, false, "[{minecraft:keep_inventory true false}]")
	checkRules(t, dir, true, "[{minecraft:keep_inventory false true}]")
}
