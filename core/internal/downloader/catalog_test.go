package downloader

import (
	"errors"
	"testing"
)

func TestMCVersionListHelpers(t *testing.T) {
	list := MCVersionList{
		Stable: []string{"1.21.11", "1.21.10", "1.21.9", "1.20.1"},
		Known:  []string{"1.21.11", "1.21.11-rc1", "1.21.10", "1.21.9", "1.20.1"},
	}

	if !list.Supports("1.21.11-rc1") || list.Supports("1.19") {
		t.Error("Supports deberia mirar Known")
	}
	if list.Newest() != "1.21.11" {
		t.Errorf("Newest = %q", list.Newest())
	}
	if got := list.Closest("1.21.12", 2); len(got) != 2 || got[0] != "1.21.11" {
		t.Errorf("Closest = %v", got)
	}
	if (MCVersionList{}).Newest() != "" {
		t.Error("sin versiones Newest deberia ser vacio")
	}
}

func TestLoaderVersionListDefaultPrefersStable(t *testing.T) {
	if got := (LoaderVersionList{Latest: "2", Stable: "1"}).Default(); got != "1" {
		t.Errorf("got %q", got)
	}
	if got := (LoaderVersionList{Latest: "2"}).Default(); got != "2" {
		t.Errorf("sin estable deberia usar la mas reciente, got %q", got)
	}
}

func TestLoaderVersionListAccepts(t *testing.T) {
	listed := LoaderVersionList{Latest: "0.16.0", Known: []string{"0.16.0", "0.15.11"}}
	if !listed.Accepts("0.15.11") || listed.Accepts("0.1.0") || listed.Accepts("") {
		t.Error("con listado solo deberia aceptar las publicadas")
	}

	forge := LoaderVersionList{Latest: "47.3.0", Stable: "47.2.0"}
	if !forge.Accepts("47.1.0") {
		t.Error("sin listado (Forge) deberia aceptar cualquiera, como el CLI")
	}
}

func TestLoaderVersionsForSpecialLoaders(t *testing.T) {
	list, err := LoaderVersionsFor("vanilla", "1.21.1")
	if err != nil || list.Latest != "" {
		t.Errorf("vanilla no tiene version propia: %+v, %v", list, err)
	}
	if _, err := LoaderVersionsFor("arclight", "1.21.1"); !errors.Is(err, ErrNeedsArclightBase) {
		t.Errorf("got %v", err)
	}
	if _, err := LoaderVersionsFor("bukkit", "1.21.1"); err == nil {
		t.Error("deberia rechazar un loader desconocido")
	}
	if _, err := MCVersionsFor("bukkit"); err == nil {
		t.Error("deberia rechazar un loader desconocido")
	}
}
