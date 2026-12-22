package web

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"net/http"
	"testing"
)

func (c *client) putIcon(data []byte) (int, map[string]any) {
	c.t.Helper()
	req, _ := http.NewRequest("PUT", c.base+"/api/instances/mia/icon", bytes.NewReader(data))
	req.Header.Set("X-Requested-With", "msm")
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	return resp.StatusCode, decode(resp.Body)
}

func pngOf(width, height int) []byte {
	var buffer bytes.Buffer
	png.Encode(&buffer, image.NewRGBA(image.Rect(0, 0, width, height)))
	return buffer.Bytes()
}

func TestInstanceIcon(t *testing.T) {
	panel, _, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	viewer := c.user("mira", map[string]any{"mia": c.role("Mirar")})

	good := pngOf(64, 64)
	for name, data := range map[string][]byte{
		"otra medida": pngOf(128, 128), "no es png": []byte("<svg onload=alert(1)>"), "vacio": nil,
		"cortado": good[:len(good)-20], "enorme": make([]byte, maxIconBytes+1),
	} {
		if status, body := c.putIcon(data); status != http.StatusBadRequest || errorCode(body) != codeIconInvalid {
			t.Errorf("%s: got %d %v", name, status, body)
		}
	}
	if status, _ := viewer.putIcon(good); status != http.StatusForbidden {
		t.Errorf("sin permiso: got %d", status)
	}

	status, body := c.putIcon(good)
	if status != http.StatusOK || body["icon"] == nil {
		t.Fatalf("got %d %v", status, body)
	}
	// lo ve cualquiera que tenga acceso
	resp, err := viewer.http.Get(c.base + "/api/instances/mia/icon")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !bytes.Equal(raw, good) || resp.Header.Get("Content-Type") != "image/png" {
		t.Errorf("got %d bytes %v", len(raw), resp.Header)
	}

	if status, body := c.do("DELETE", "/api/instances/mia/icon", nil); status != http.StatusOK || body["icon"] != nil {
		t.Errorf("got %d %v", status, body)
	}
	if status, _ := c.do("GET", "/api/instances/mia/icon", nil); status != http.StatusNotFound {
		t.Errorf("got %d", status)
	}
}
