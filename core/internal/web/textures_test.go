package web

import (
	"io"
	"net/http"
	"os"
	"testing"

	"minecraft-manager/internal/downloader"
)

func TestBackgroundTextures(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	panel.texturesDir = t.TempDir()
	panel.ops.downloadTextures = func(dir string) error {
		for _, block := range downloader.BlockTextures {
			if err := os.WriteFile(downloader.TexturePath(dir, block), []byte(block), 0644); err != nil {
				return err
			}
		}
		os.WriteFile(downloader.TexturePath(dir, downloader.FireTexture), []byte("fuego"), 0644)
		return os.WriteFile(downloader.TexturePath(dir, "secreto"), nil, 0644)
	}
	// sin cookies: la pantalla de inicio de sesion tambien las usa
	get := func(block string) (int, string, http.Header) {
		t.Helper()
		response, err := http.Get(c.base + "/api/textures/" + block)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, _ := io.ReadAll(response.Body)
		return response.StatusCode, string(body), response.Header
	}

	if _, body := c.do("GET", "/api/textures", nil); body["installed"] != false || body["fire"] != false {
		t.Errorf("todavía no se descargaron: %v", body)
	}
	if status, _, header := get("dirt"); status != http.StatusNotFound || header.Get("Cache-Control") != "no-store" {
		t.Errorf("sin descargar: %d, Cache-Control %q", status, header.Get("Cache-Control"))
	}

	_, job := c.do("POST", "/api/tools/textures/download", nil)
	waitJob(t, c, job["id"].(string), "succeeded")

	if _, body := c.do("GET", "/api/textures", nil); body["installed"] != true || body["fire"] != true || len(body["blocks"].([]any)) != len(downloader.BlockTextures) {
		t.Errorf("got %v", body)
	}
	if status, body, header := get("dirt"); status != http.StatusOK || body != "dirt" || header.Get("Content-Type") != "image/png" {
		t.Errorf("got %d %q %v", status, body, header)
	}
	if status, body, _ := get(downloader.FireTexture); status != http.StatusOK || body != "fuego" {
		t.Errorf("got %d %q", status, body)
	}
	for _, block := range []string{"secreto", "..%2Fpanel_users.json", "dirt.png"} {
		if status, _, _ := get(block); status != http.StatusNotFound {
			t.Errorf("%s: solo se sirven los bloques de la lista, got %d", block, status)
		}
	}
}
