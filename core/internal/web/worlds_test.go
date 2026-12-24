package web

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/supervisor"
	"minecraft-manager/internal/world"
)

func TestWorldEndpoints(t *testing.T) {
	panel, fake, c := setup(t)
	c.loginAsAdmin(panel)
	c.do("POST", "/api/instances", map[string]any{"name": "mia"})
	dir := instance.Dir("mia")
	instance.SaveMeta(dir, instance.InstanceMeta{LoaderType: "paper", MCVersion: "1.21.1"})
	base := "/api/instances/mia/worlds"

	var packed bytes.Buffer
	out := zip.NewWriter(&packed)
	for _, name := range []string{"casa/level.dat", "casa/region/a", "casa_nether/DIM-1/a"} {
		file, _ := out.Create(name)
		io.WriteString(file, name)
	}
	out.Close()

	fake.setState("mia", supervisor.StateRunning)
	status, job := c.upload(base+"/upload", "file", "x.zip", packed.String())
	if status != http.StatusAccepted {
		t.Fatalf("got %d %v", status, job)
	}
	waitJob(t, c, job["id"].(string), "succeeded")
	if leftovers, _ := filepath.Glob(filepath.Join(dir, ".msm-*")); len(leftovers) != 0 {
		t.Errorf("quedo %v", leftovers)
	}
	if status, body := c.do("POST", base+"/casa/use", nil); status != http.StatusConflict || errorCode(body) != codeWorldStopFirst {
		t.Errorf("andando: got %d %v", status, body)
	}

	fake.setState("mia", supervisor.StateStopped)
	if status, body := c.do("POST", base+"/casa/use", nil); status != http.StatusConflict || errorCode(body) != "properties.missing" {
		t.Errorf("sin server.properties: got %d %v", status, body)
	}
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("motd=x\n"), 0644)
	if status, _ := c.do("POST", base+"/casa/use", nil); status != http.StatusOK {
		t.Errorf("got %d", status)
	}
	if list := c.list(base); len(list) != 1 || list[0]["name"] != "casa" || list[0]["active"] != true {
		t.Errorf("got %v", list)
	}

	fake.setState("mia", supervisor.StateRunning)
	if status, body := c.do("GET", base+"/casa/download", nil); status != http.StatusConflict || errorCode(body) != codeWorldStopFirst {
		t.Errorf("got %d %v", status, body)
	}
	fake.setState("mia", supervisor.StateStopped)
	resp, err := c.http.Get(c.base + base + "/casa/download")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw))); err != nil || len(archive.File) != 3 || archive.File[2].Name != "casa/DIM-1/a" {
		t.Errorf("descarga: %v %s", err, raw)
	}

	if status, body := c.do("PATCH", base+"/casa", map[string]any{"name": "plugins"}); errorCode(body) != world.CodeNameInvalid {
		t.Errorf("got %d %v", status, body)
	}
	if status, _ := c.do("PATCH", base+"/casa", map[string]any{"name": "hogar"}); status != http.StatusOK {
		t.Errorf("got %d", status)
	}
	if status, _ := c.do("POST", base, map[string]any{"name": "nuevo", "seed": "7", "worldType": "flat"}); status != http.StatusOK {
		t.Errorf("got %d", status)
	}
	if status, _ := c.do("DELETE", base+"/hogar", nil); status != http.StatusOK {
		t.Errorf("got %d", status)
	}
	if status, body := c.do("DELETE", base+"/..%2F..%2Fotra", nil); status != http.StatusNotFound {
		t.Errorf("got %d %v", status, body)
	}
	if list := c.list(base); len(list) != 1 || list[0]["name"] != "nuevo" || list[0]["exists"] != false {
		t.Errorf("got %v", list)
	}

	status, job = c.upload(base+"/upload", "file", "x.zip", "no es un zip")
	if status != http.StatusAccepted {
		t.Fatalf("got %d %v", status, job)
	}
	if failed := waitJob(t, c, job["id"].(string), "failed"); errorCode(failed) != world.CodeNotZip {
		t.Errorf("got %v", failed)
	}
}

func TestNewerWorld(t *testing.T) {
	for _, test := range []struct {
		world, server string
		want          bool
	}{{"1.21.4", "1.21.1", true}, {"26.1", "1.21.11", true}, {"1.20", "1.21", false}, {"25w14a", "1.21", false}, {"", "1.21", false}, {"1.21", "", false}} {
		if got := newerWorld(test.world, test.server); got != test.want {
			t.Errorf("%v: got %v", test, got)
		}
	}
}
