package downloader

import (
	"archive/zip"
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func clientJar(t *testing.T, textures map[string][]byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "client.jar")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	jar := zip.NewWriter(file)
	for block, data := range textures {
		entry, err := jar.Create("assets/minecraft/textures/block/" + block + ".png")
		if err != nil {
			t.Fatal(err)
		}
		entry.Write(data)
	}
	if err := jar.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func fakeTextures(t *testing.T) map[string][]byte {
	t.Helper()
	var texture bytes.Buffer
	if err := png.Encode(&texture, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	all := map[string][]byte{}
	for _, block := range allTextures() {
		all[block] = texture.Bytes()
	}
	return all
}

func TestExtractBlockTextures(t *testing.T) {
	textures := fakeTextures(t)
	dir := t.TempDir()
	if err := extractBlockTextures(clientJar(t, textures), dir); err != nil {
		t.Fatal(err)
	}
	for _, block := range allTextures() {
		got, err := os.ReadFile(TexturePath(dir, block))
		if err != nil || !bytes.Equal(got, textures[block]) {
			t.Errorf("%s: no quedó igual que en el jar (%v)", block, err)
		}
	}
}

func TestExtractBlockTexturesIsAllOrNothing(t *testing.T) {
	last := BlockTextures[len(BlockTextures)-1]
	missing, broken := fakeTextures(t), fakeTextures(t)
	delete(missing, last)
	broken[last] = []byte("no es un png")

	for name, textures := range map[string]map[string][]byte{"falta una": missing, "una rota": broken} {
		dir := t.TempDir()
		if err := extractBlockTextures(clientJar(t, textures), dir); err == nil {
			t.Errorf("%s: debería fallar", name)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Errorf("%s: no debería dejar texturas a medias: %v", name, entries)
		}
	}
}
