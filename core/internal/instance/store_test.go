package instance

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestValidateName(t *testing.T) {
	for _, name := range []string{"mi_server", "survival-hardcore", "Server2"} {
		if err := ValidateName(name); err != nil {
			t.Errorf("%q deberia ser valido: %v", name, err)
		}
	}
	for _, name := range []string{"", ".", "..", "a/b", `a\b`, "con espacio", "../fuera", "C:algo"} {
		if err := ValidateName(name); err == nil {
			t.Errorf("%q deberia ser invalido", name)
		}
	}
}

func TestCreateSavesMetaAndRejectsDuplicates(t *testing.T) {
	t.Chdir(t.TempDir())

	path, err := Create("mi_server", InstanceMeta{RAMGB: 6, TunnelProvider: "ngrok"})
	if err != nil {
		t.Fatal(err)
	}
	meta, err := LoadMeta(path)
	if err != nil {
		t.Fatal(err)
	}
	if meta.RAMGB != 6 || meta.TunnelProvider != "ngrok" {
		t.Errorf("got %+v", meta)
	}

	if _, err := Create("mi_server", InstanceMeta{}); !errors.Is(err, ErrExists) {
		t.Errorf("got %v, want ErrExists", err)
	}
}

func TestRemoveStaysInsideInstancesDir(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if _, err := Create("borrable", InstanceMeta{}); err != nil {
		t.Fatal(err)
	}

	if err := Remove("."); err == nil {
		t.Fatal("no deberia aceptar borrar instances/ completo")
	}
	if err := Remove("../" + filepath.Base(dir)); err == nil {
		t.Fatal("no deberia aceptar salirse de instances/")
	}
	if _, err := os.Stat(Dir("borrable")); err != nil {
		t.Fatal("un nombre invalido no deberia haber borrado nada")
	}

	if err := Remove("borrable"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(Dir("borrable")); !os.IsNotExist(err) {
		t.Error("deberia haberse borrado")
	}
	if err := Remove("borrable"); !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
}

func TestListReadsMetaAndPort(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := Create("con_todo", InstanceMeta{LoaderType: "paper", TunnelProvider: "none"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(Dir("con_todo"), "server.properties"), []byte("server-port=25570\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(Dir("a_mano"), 0755); err != nil {
		t.Fatal(err)
	}

	summaries, err := List()
	if err != nil {
		t.Fatal(err)
	}
	if len(summaries) != 2 {
		t.Fatalf("got %d instancias", len(summaries))
	}

	byName := map[string]Summary{}
	for _, s := range summaries {
		byName[s.Name] = s
	}
	full := byName["con_todo"]
	if full.Meta == nil || full.Meta.LoaderType != "paper" || full.Port != 25570 || full.Tunnel() != "none" {
		t.Errorf("got %+v", full)
	}
	bare := byName["a_mano"]
	if bare.Meta != nil || bare.Port != 0 || bare.Tunnel() != DefaultTunnel {
		t.Errorf("got %+v", bare)
	}
}

func TestGetUnknownInstance(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := Get("no_existe"); !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
}

func TestCleanDomain(t *testing.T) {
	for input, want := range map[string]string{
		"survival.midominio.com": "survival.midominio.com", " Survival.MiDominio.COM. ": "survival.midominio.com", "mc.xn--ejemplo-9za.cl": "mc.xn--ejemplo-9za.cl",
		"": "", "localhost": "", "200.1.2.3": "", "http://mc.com": "", "mc.com:25565": "", "a b.com": "", "-mc.com": "", "mc..com": "", "ñandu.cl": "",
	} {
		got, err := CleanDomain(input)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%q: got %q %v", input, got, err)
		}
	}
}

func TestPromptDomain(t *testing.T) {
	if got := PromptDomain(readerFor("mal\nMC.ejemplo.com\n"), ""); got != "mc.ejemplo.com" {
		t.Errorf("got %q", got)
	}
	if got := PromptDomain(readerFor("\n"), "mc.ejemplo.com"); got != "mc.ejemplo.com" {
		t.Errorf("Enter deja el actual: got %q", got)
	}
}
