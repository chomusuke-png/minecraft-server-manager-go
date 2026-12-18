package properties

import (
	"os"
	"path/filepath"
	"testing"
)

const sample = "#Minecraft server properties\n#Thu Dec 18 12:00:00 CLT 2026\nmotd=Hola\nlevel-type=minecraft\\:normal\nserver-port=25565\nmax-players=20\n"

func writeSample(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "server.properties"), []byte(sample), 0644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestReadKeepsOrderAndRawValues(t *testing.T) {
	entries, err := Read(writeSample(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 4 || entries[0].Key != "motd" || entries[1].Value != `minecraft\:normal` {
		t.Errorf("got %+v", entries)
	}
}

func TestSetKeepsCommentsAndAppendsNewKeys(t *testing.T) {
	dir := writeSample(t)
	if err := Set(dir, map[string]string{"motd": "Chao", "pvp": "false", "allow-nether": "true"}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	want := "#Minecraft server properties\n#Thu Dec 18 12:00:00 CLT 2026\nmotd=Chao\nlevel-type=minecraft\\:normal\nserver-port=25565\nmax-players=20\nallow-nether=true\npvp=false\n"
	if string(got) != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if value, _ := Value(dir, "pvp"); value != "false" {
		t.Errorf("got %q", value)
	}
}

func TestSetRejectsBadInput(t *testing.T) {
	dir := writeSample(t)
	for _, changes := range []map[string]string{
		{"motd": "dos\nlineas"},
		{"Clave Rara": "x"},
		{"a=b": "x"},
		{"server-port": "99999"},
		{"server-port": "abc"},
	} {
		if err := Set(dir, changes); err == nil {
			t.Errorf("%v deberia rechazarse", changes)
		}
	}
	got, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	if string(got) != sample {
		t.Error("un cambio invalido no deberia tocar el archivo")
	}
}

func TestSetWithoutFile(t *testing.T) {
	if err := Set(t.TempDir(), map[string]string{"motd": "x"}); err == nil {
		t.Error("sin server.properties deberia fallar")
	}
}
