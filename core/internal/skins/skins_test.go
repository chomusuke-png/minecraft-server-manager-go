package skins

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

var (
	skinColor = color.NRGBA{200, 150, 100, 255}
	hatColor  = color.NRGBA{10, 20, 30, 255}
)

// skin tiene la cara de un color y, encima, un sombrero que tapa la primera
// fila. con full el sombrero tapa todo
func skin(height int, full bool) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 64, height))
	for y := range 8 {
		for x := range 8 {
			img.Set(8+x, 8+y, skinColor)
			if y == 0 || full {
				img.Set(40+x, 8+y, hatColor)
			}
		}
	}
	var out bytes.Buffer
	png.Encode(&out, img)
	return out.Bytes()
}

func fakeMojang(t *testing.T, texture []byte) (*Client, *atomic.Int32) {
	t.Helper()
	var asked atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("GET /name/{name}", func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		switch r.PathValue("name") {
		case "Steve":
			w.Write([]byte(`{"id": "abc", "name": "Steve"}`))
		case "Roto":
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	mux.HandleFunc("GET /profile/abc", func(w http.ResponseWriter, _ *http.Request) {
		// la direccion no se usa: solo el nombre del final
		value := base64.StdEncoding.EncodeToString([]byte(`{"textures": {"SKIN": {"url": "http://otro.sitio/texture/abc123"}}}`))
		w.Write([]byte(`{"properties": [{"name": "textures", "value": "` + value + `"}]}`))
	})
	mux.HandleFunc("GET /texture/abc123", func(w http.ResponseWriter, _ *http.Request) { w.Write(texture) })
	mux.HandleFunc("GET /restored/aa03", func(w http.ResponseWriter, _ *http.Request) { w.Write(texture) })
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client := New()
	client.Profiles, client.Sessions, client.Textures = server.URL+"/name/", server.URL+"/profile/", server.URL+"/texture/"
	return client, &asked
}

func TestHead(t *testing.T) {
	cases := map[string]struct {
		texture []byte
		top     color.NRGBA
	}{
		"con sombrero":                   {skin(64, false), hatColor},
		"vieja con sombrero":             {skin(32, false), hatColor},
		"vieja con esa parte sin borrar": {skin(32, true), skinColor},
	}
	for name, each := range cases {
		client, asked := fakeMojang(t, each.texture)
		data, err := client.Head("", "Steve")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		face, err := png.Decode(bytes.NewReader(data))
		if err != nil || face.Bounds().Dx() != 8 || face.Bounds().Dy() != 8 {
			t.Fatalf("%s: %v %v", name, err, face)
		}
		at := func(y int) color.NRGBA { return color.NRGBAModel.Convert(face.At(3, y)).(color.NRGBA) }
		if at(0) != each.top || at(5) != skinColor {
			t.Errorf("%s: got %v %v", name, at(0), at(5))
		}
		// los nombres no distinguen mayusculas, y no se vuelve a preguntar
		if _, err := client.Head("", "steve"); err != nil || asked.Load() != 1 {
			t.Errorf("%s: %v, %d consultas", name, err, asked.Load())
		}
	}
}

func TestName(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /11111111111141118111111111111111", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{"name": "Steve"}`)) })
	mux.HandleFunc("GET /", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	server := httptest.NewServer(mux)
	defer server.Close()
	client := New()
	client.Sessions = server.URL + "/"
	if name, err := client.Name("11111111-1111-4111-8111-111111111111"); err != nil || name != "Steve" {
		t.Errorf("got %q %v", name, err)
	}
	if name, err := client.Name("22222222-2222-4222-8222-222222222222"); err != ErrNoHead || name != "" {
		t.Errorf("got %q %v", name, err)
	}
}

func TestPlayersWithoutHead(t *testing.T) {
	client, asked := fakeMojang(t, nil)
	for range 2 {
		if _, err := client.Head("", "Nadie"); err != ErrNoHead {
			t.Errorf("got %v", err)
		}
	}
	if asked.Load() != 1 {
		t.Errorf("tambien se recuerda que no existe: %d consultas", asked.Load())
	}
	for _, name := range []string{".Bedrock", "*Bedrock", "../x", "", strings.Repeat("a", 17)} {
		if _, err := client.Head("", name); err != ErrNoHead {
			t.Errorf("%q: got %v", name, err)
		}
	}
	if asked.Load() != 1 {
		t.Error("los de Bedrock no se preguntan")
	}
	if _, err := client.Head("", "Roto"); err == nil || err == ErrNoHead {
		t.Errorf("got %v", err)
	}
	// una imagen que no es una skin
	broken, _ := fakeMojang(t, []byte("no es un png"))
	if _, err := broken.Head("", "Steve"); err == nil {
		t.Error("deberia fallar")
	}
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func skinFile(texture string) string {
	value := base64.StdEncoding.EncodeToString([]byte(`{"textures": {"SKIN": {"url": "http://textures.minecraft.net/texture/` + texture + `"}}}`))
	return `{"value": "` + value + `", "signature": "x"}`
}

// los archivos son como los que escribe SkinsRestorer 15.12.7
func TestRestoredSkin(t *testing.T) {
	dir := t.TempDir()
	const plugin = "plugins/SkinsRestorer/"
	write(t, dir, "usercache.json", `[{"name": "Otro", "uuid": "11111111-0000-4000-8000-000000000001"}, {"name": "Propia", "uuid": "11111111-0000-4000-8000-000000000002"}, {"name": ".Bedrock", "uuid": "00000000-0000-0000-0009-01f000000003"}, {"name": "SinPoner", "uuid": "11111111-0000-4000-8000-000000000004"}, {"name": "Malo", "uuid": "11111111-0000-4000-8000-000000000005"}]`)
	write(t, dir, "server.properties", "online-mode=false\n")
	player := func(id, skin string) { write(t, dir, plugin+"players/"+id+".player", `{"skinIdentifier": `+skin+`}`) }
	player("11111111-0000-4000-8000-000000000001", `{"identifier": "61699b2e-d327-4a01-9f1e-0ea8c3f06bc6", "type": "PLAYER"}`)
	write(t, dir, plugin+"skins/61699b2e-d327-4a01-9f1e-0ea8c3f06bc6.playerskin", skinFile("aa01"))
	player("11111111-0000-4000-8000-000000000002", `{"identifier": "mi_skin", "type": "CUSTOM"}`)
	write(t, dir, plugin+"skins/mi_skin.customskin", skinFile("aa02"))
	player("00000000-0000-0000-0009-01f000000003", `{"identifier": "https://textures.minecraft.net/texture/7fd9ba42a7c81eeea22f1524271ae85a8e045ce0af5a6ae16c6406ae917e68b5", "skinVariant": "CLASSIC", "type": "URL"}`)
	write(t, dir, plugin+"skins/a997aff4d9c57e1a5ee9f0e80a7ac98ab2ebc865546d5d3a4733b7e02b3bec57_CLASSIC.urlskin", skinFile("aa03"))
	player("11111111-0000-4000-8000-000000000004", `null`)
	player("11111111-0000-4000-8000-000000000005", `{"identifier": "../../../secreto", "type": "CUSTOM"}`)
	write(t, dir, "secreto.customskin", skinFile("bad0"))
	// sin cuenta premium, y todavia no esta en ninguna lista
	player(offlineID("Pirata"), `{"identifier": "mi_skin", "type": "CUSTOM"}`)

	for name, want := range map[string]string{
		"Otro": "aa01", "propia": "aa02", ".Bedrock": "aa03", "SinPoner": "", "Malo": "", "Pirata": "aa02", "Nadie": "",
	} {
		if got := RestoredSkin(dir, name); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
	if got := RestoredSkin(t.TempDir(), "Otro"); got != "" {
		t.Errorf("sin el plugin: got %q", got)
	}

	// se usa esa en vez de la de la cuenta, tambien para uno de Bedrock
	client, asked := fakeMojang(t, skin(64, false))
	client.Textures = strings.TrimSuffix(client.Textures, "texture/") + "restored/"
	if _, err := client.Head(dir, ".Bedrock"); err != nil || asked.Load() != 0 {
		t.Errorf("got %v, %d consultas a la cuenta", err, asked.Load())
	}
}

func TestOfflineID(t *testing.T) {
	// el que calcula Java con UUID.nameUUIDFromBytes
	if got := offlineID("Notch"); got != "b50ad385-829d-3141-a216-7e7d7539ba7f" {
		t.Errorf("got %s", got)
	}
}
