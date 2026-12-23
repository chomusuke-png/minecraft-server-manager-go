package downloader

import "testing"

func TestGameName(t *testing.T) {
	names := map[string]string{"block.minecraft.dirt": "Tierra", "item.create.wrench": "Llave"}
	for _, each := range []struct {
		names    map[string]string
		id, want string
	}{
		{names, "minecraft:dirt", "Tierra"},
		{names, "create:wrench", "Llave"},
		{names, "minecraft:iron_ore", "Iron ore"},
		{names, "create:cogwheel", "create:cogwheel"},
		{nil, "minecraft:dirt", "Dirt"},
		{nil, "minecraft:", "minecraft:"},
		{nil, "", ""},
	} {
		if got := GameName(each.names, each.id, "item", "block"); got != each.want {
			t.Errorf("%q: got %q", each.id, got)
		}
	}
	if new(GameNames).In("en") != nil {
		t.Error("en ingles no hace falta bajar nada")
	}
}
