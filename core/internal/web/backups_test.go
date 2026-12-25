package web

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"minecraft-manager/internal/backup"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/schedule"
	"minecraft-manager/internal/service"
	"minecraft-manager/internal/supervisor"
)

type fakeBackups struct {
	store     backup.Store
	copies    []backup.Copy
	options   []backup.CreateOptions
	manifest  backup.Manifest
	restored  []string
	onCreate  func()
	cleaned   []int
	unchanged bool
	skipped   []string
	check     backup.Check
	verified  []bool
	verifyErr error
}

func newFakeBackups(store backup.Store) *fakeBackups { return &fakeBackups{store: store} }

func (f *fakeBackups) Exists() bool                 { return len(f.copies) > 0 }
func (f *fakeBackups) Bytes() int64                 { return 1234 }
func (f *fakeBackups) List() ([]backup.Copy, error) { return f.copies, nil }

func (f *fakeBackups) Manifest(id string) (backup.Manifest, error) {
	if !slices.ContainsFunc(f.copies, func(c backup.Copy) bool { return c.ID == id }) {
		return backup.Manifest{}, i18n.NewError(backup.CodeNotFound, nil)
	}
	return f.manifest, nil
}

func (f *fakeBackups) Create(_ string, options backup.CreateOptions, _ backup.Progress) ([]string, error) {
	f.options = append(f.options, options)
	if f.onCreate != nil {
		f.onCreate()
	}
	if options.Check != nil {
		if err := options.Check(); err != nil {
			return nil, err
		}
	}
	item := backup.Copy{ID: strings.Repeat("a", 64), Time: time.Now(), Kind: options.Kind, Note: options.Note, Skipped: f.skipped}
	f.copies = append([]backup.Copy{item}, f.copies...)
	return f.skipped, nil
}

func (f *fakeBackups) LastCheck() backup.Check { return f.check }

func (f *fakeBackups) Verify(full bool) error {
	f.verified = append(f.verified, full)
	f.check = backup.Check{Time: time.Now(), Damaged: f.verifyErr != nil}
	return f.verifyErr
}

func (f *fakeBackups) Restore(id, dir string, _ backup.RestoreOptions, _ backup.Progress) (backup.Manifest, error) {
	f.restored = append(f.restored, id)
	meta := instance.InstanceMeta{LoaderType: f.manifest.LoaderType, MCVersion: f.manifest.MCVersion, LoaderVersion: f.manifest.LoaderVersion}
	return f.manifest, instance.SaveMeta(dir, meta)
}

func (f *fakeBackups) Delete(string) error          { f.copies = nil; return nil }
func (f *fakeBackups) Clean(keep int) error         { f.cleaned = append(f.cleaned, keep); return nil }
func (f *fakeBackups) Changed(string) (bool, error) { return !f.unchanged, nil }

func (f *fakeBackups) Pin(id string, pinned bool) error {
	_, err := f.Manifest(id)
	if err == nil {
		f.copies[0].Pinned = pinned
	}
	return err
}

func (f *fakeBackups) Archive(_ context.Context, id string, ready func(backup.Copy) io.Writer) error {
	if _, err := f.Manifest(id); err != nil {
		return err
	}
	_, err := io.WriteString(ready(f.copies[0]), "zip")
	return err
}

func withBackups(t *testing.T) (*Server, *fakeServers, *client, *fakeBackups) {
	t.Helper()
	panel, servers, c := setup(t)
	c.loginAsAdmin(panel)
	fake := &fakeBackups{check: backup.Check{Time: time.Now()}}
	panel.ops.backups = func(store backup.Store) backups { fake.store = store; return fake }
	if _, err := instance.Create("mia", instance.InstanceMeta{LoaderType: "paper", MCVersion: "1.21.1", LoaderVersion: "133"}); err != nil {
		t.Fatal(err)
	}
	return panel, servers, c, fake
}

func backupJob(t *testing.T, c *client, method, path, state string, body any) map[string]any {
	t.Helper()
	status, job := c.do(method, path, body)
	if status != http.StatusAccepted {
		t.Fatalf("%s %s: %d %v", method, path, status, job)
	}
	return waitJob(t, c, job["id"].(string), state)
}

const copyPath = "/api/instances/mia/backups/"

func TestBackupStoppedServer(t *testing.T) {
	_, servers, c, fake := withBackups(t)

	if _, body := c.do("GET", "/api/instances/mia/backups", nil); len(body["backups"].([]any)) != 0 {
		t.Fatalf("got %v", body)
	}
	backupJob(t, c, "POST", "/api/instances/mia/backups", "succeeded", map[string]string{"note": " antes del evento "})
	if len(servers.commands) != 0 || fake.options[0].Live || fake.options[0].Note != "antes del evento" {
		t.Errorf("got %v %+v", servers.commands, fake.options)
	}
	if fake.store.Name != "mia" || fake.store.JarName != "server.jar" {
		t.Errorf("got %+v", fake.store)
	}
	_, body := c.do("GET", "/api/instances/mia/backups", nil)
	if len(body["backups"].([]any)) != 1 || body["bytes"] != float64(1234) {
		t.Errorf("got %v", body)
	}
	if _, body := c.do("POST", "/api/instances/mia/backups", map[string]string{"note": strings.Repeat("a", maxBackupNote+1)}); errorCode(body) != codeBackupNoteInvalid {
		t.Errorf("got %v", body)
	}

	response, err := c.http.Get(c.base + copyPath + strings.Repeat("a", 64) + "/download")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	if string(data) != "zip" || !strings.Contains(response.Header.Get("Content-Disposition"), "mia-") {
		t.Errorf("got %q %v", data, response.Header)
	}
	if status, body := c.do("GET", copyPath+"bbbbbbbb/download", nil); status != http.StatusNotFound {
		t.Errorf("got %d %v", status, body)
	}

	backupJob(t, c, "DELETE", copyPath+strings.Repeat("a", 64), "succeeded", nil)
	if len(fake.copies) != 0 {
		t.Error("deberia borrarla")
	}
}

// console responde como Minecraft: un jugador que escribe la misma frase no
// cuenta como guardado
func console(commands []string) []supervisor.Line {
	lines := []supervisor.Line{}
	if slices.Contains(commands, "mia: save-all flush") {
		lines = append(lines,
			supervisor.Line{Seq: 3, Text: "[10:00:00 INFO]: <Steve> ]: Saved the gam"},
			supervisor.Line{Seq: 4, Text: "\x1b[32m[10:00:01 INFO]: Saved the game\x1b[0m"})
	}
	return lines
}

func TestBackupRunningServerPausesSaving(t *testing.T) {
	_, servers, c, fake := withBackups(t)
	servers.states["mia"] = supervisor.StateRunning
	servers.logs = console
	during := 0
	fake.onCreate = func() { during = len(servers.commands) }

	backupJob(t, c, "POST", "/api/instances/mia/backups", "succeeded", nil)
	want := []string{"mia: save-off", "mia: save-all flush", "mia: save-on"}
	if !slices.Equal(servers.commands, want) || during != 2 || !fake.options[0].Live {
		t.Errorf("got %v, durante %d", servers.commands, during)
	}

	fake.copies, servers.commands = nil, nil
	fake.onCreate = func() { _ = servers.Stop("mia") }
	job := backupJob(t, c, "POST", "/api/instances/mia/backups", "failed", nil)
	if errorCode(job) != codeBackupServerChanged || len(fake.copies) != 0 {
		t.Errorf("got %v", job)
	}
}

func TestBackupTurnsSavingBackOnAfterAnError(t *testing.T) {
	_, servers, c, fake := withBackups(t)
	servers.states["mia"] = supervisor.StateRunning

	job := backupJob(t, c, "POST", "/api/instances/mia/backups", "failed", nil)
	if errorCode(job) != codeBackupSaveTimeout || len(fake.options) != 0 {
		t.Errorf("got %v", job)
	}
	if last := servers.commands[len(servers.commands)-1]; last != "mia: save-on" {
		t.Errorf("el servidor quedo sin guardar: %v", servers.commands)
	}

	servers.states["mia"] = supervisor.StateStarting
	if status, body := c.do("POST", "/api/instances/mia/backups", nil); status != http.StatusConflict || errorCode(body) != codeBackupNotReady {
		t.Errorf("got %d %v", status, body)
	}
}

func TestRestoreInstallsTheServerOfTheBackup(t *testing.T) {
	panel, servers, c, fake := withBackups(t)
	id := strings.Repeat("a", 64)
	fake.copies = []backup.Copy{{ID: id}}
	jar := filepath.Join(instance.Dir("mia"), "server.jar")
	if err := os.WriteFile(jar, nil, 0644); err != nil {
		t.Fatal(err)
	}
	var installed []service.InstallRequest
	var installErr error
	panel.ops.install = func(dir string, request service.InstallRequest, _ string) (*instance.InstanceMeta, error) {
		installed = append(installed, request)
		return &instance.InstanceMeta{}, installErr
	}

	servers.states["mia"] = supervisor.StateRunning
	if status, _ := c.do("POST", copyPath+id+"/restore", nil); status != http.StatusConflict {
		t.Errorf("con el servidor andando no se puede: %d", status)
	}
	servers.states["mia"] = supervisor.StateStopped

	fake.manifest = backup.Manifest{LoaderType: "paper", MCVersion: "1.21.1", LoaderVersion: "133"}
	backupJob(t, c, "POST", copyPath+id+"/restore", "succeeded", nil)
	if len(installed) != 0 || len(fake.restored) != 1 {
		t.Errorf("es el mismo servidor, no hay que instalar: %v", installed)
	}

	fake.manifest.MCVersion, fake.manifest.LoaderVersion = "1.20.4", "499"
	backupJob(t, c, "POST", copyPath+id+"/restore", "succeeded", nil)
	if len(installed) != 1 || installed[0].MCVersion != "1.20.4" || installed[0].LoaderVersion != "499" {
		t.Errorf("got %+v", installed)
	}

	// el .jar de otra version no puede quedar para arrancar ese mundo
	if err := os.WriteFile(jar, nil, 0644); err != nil {
		t.Fatal(err)
	}
	installErr = errors.New("sin internet")
	fake.manifest.MCVersion = "1.19.4"
	job := backupJob(t, c, "POST", copyPath+id+"/restore", "failed", nil)
	if errorCode(job) != codeBackupNoServer || fileExists(jar) {
		t.Errorf("got %v", job)
	}
}

func TestDownloadingABackupNeedsFiles(t *testing.T) {
	_, _, c, fake := withBackups(t)
	id := strings.Repeat("a", 64)
	fake.copies = []backup.Copy{{ID: id}}
	role := c.role("Copias", permBackups)
	other := c.user("ana", map[string]any{"mia": role})
	if status, body := other.do("GET", copyPath+id+"/download", nil); status != http.StatusForbidden {
		t.Errorf("got %d %v", status, body)
	}
	if status, body := other.do("GET", copyPath+id, nil); status != http.StatusOK {
		t.Errorf("got %d %v", status, body)
	}
}

func TestBackupsFolderSetting(t *testing.T) {
	panel, _, c, fake := withBackups(t)
	other := filepath.Join(t.TempDir(), "otro disco", "copias")
	if status, body := c.do("PATCH", "/api/settings", map[string]string{"backupsPath": other}); status != http.StatusOK || body["backupsPath"] != other {
		t.Fatalf("got %d %v", status, body)
	}
	if !fileExists(other) {
		t.Error("deberia crear la carpeta elegida")
	}
	panel.backups("mia")
	if fake.store.Root != other {
		t.Errorf("got %q", fake.store.Root)
	}
	inside, _ := filepath.Abs(filepath.Join(instance.InstancesRootDir, "mia", "copias"))
	if _, body := c.do("PATCH", "/api/settings", map[string]string{"backupsPath": inside}); errorCode(body) != "settings.backups_path_inside" {
		t.Errorf("got %v", body)
	}
}

func TestPinAndKeepBackups(t *testing.T) {
	_, _, c, fake := withBackups(t)
	id := strings.Repeat("a", 64)
	fake.copies = []backup.Copy{{ID: id}}
	backupJob(t, c, "PATCH", copyPath+id, "succeeded", map[string]bool{"pinned": true})
	if !fake.copies[0].Pinned {
		t.Error("deberia fijarla")
	}
	if _, body := c.do("GET", "/api/instances/mia/backups", nil); body["keep"] != float64(schedule.DefaultKeepBackups) || body["next"] != nil {
		t.Errorf("got %v", body)
	}
	if status, body := c.do("PATCH", "/api/instances/mia/backups", map[string]int{"keep": 3}); status != http.StatusOK {
		t.Fatalf("got %d %v", status, body)
	}
	if status, _ := c.do("PATCH", "/api/instances/mia/backups", map[string]int{"keep": -1}); status != http.StatusBadRequest {
		t.Errorf("got %d", status)
	}
	backupJob(t, c, "POST", "/api/instances/mia/backups", "succeeded", nil)
	if !slices.Equal(fake.cleaned, []int{3}) {
		t.Errorf("got %v", fake.cleaned)
	}
}

func TestInstallingAnotherServerBacksUpFirst(t *testing.T) {
	panel, _, c, fake := withBackups(t)
	installs := 0
	panel.ops.install = func(string, service.InstallRequest, string) (*instance.InstanceMeta, error) {
		if installs++; installs == 1 && len(fake.options) != 1 {
			t.Error("la copia va antes de instalar")
		}
		return &instance.InstanceMeta{}, nil
	}
	install := func(state string, body map[string]any) map[string]any {
		body["loaderType"] = "paper"
		return backupJob(t, c, "POST", "/api/instances/mia/install", state, body)
	}
	install("succeeded", map[string]any{})
	if len(fake.options) != 1 || fake.options[0].Kind != backup.KindBeforeInstall {
		t.Fatalf("got %+v", fake.options)
	}
	install("succeeded", map[string]any{"skipBackup": true})
	if len(fake.options) != 1 || installs != 2 {
		t.Errorf("se pidio sin copia: %+v", fake.options)
	}

	panel.ops.installBackupTool = func(string) error { return errors.New("sin internet") }
	if job := install("failed", map[string]any{}); errorCode(job) != codeBackupBeforeInstall || installs != 2 {
		t.Errorf("sin copia no se instala: %v", job)
	}

	if _, err := instance.Create("nueva", instance.InstanceMeta{}); err != nil {
		t.Fatal(err)
	}
	backupJob(t, c, "POST", "/api/instances/nueva/install", "succeeded", map[string]any{"loaderType": "paper"})
}

func TestIncompleteBackupWarns(t *testing.T) {
	_, _, c, fake := withBackups(t)
	fake.skipped = []string{"plugins/LuckPerms/luckperms.mv.db"}
	for _, repeated := range []bool{false, true} {
		job := backupJob(t, c, "POST", "/api/instances/mia/backups", "succeeded", nil)
		warning, _ := job["warning"].(map[string]any)
		if warning["code"] != codeBackupSkipped || warning["params"].(map[string]any)["repeated"] != repeated {
			t.Errorf("got %v", job)
		}
	}
}

func TestCheckingBackups(t *testing.T) {
	panel, _, c, fake := withBackups(t)
	const checkURL = "/api/instances/mia/backups/check"
	if job := backupJob(t, c, "POST", checkURL, "failed", nil); errorCode(job) != backup.CodeNotFound {
		t.Errorf("sin copias no hay que revisar: %v", job)
	}
	backupJob(t, c, "POST", "/api/instances/mia/backups", "succeeded", nil)
	if len(fake.verified) != 0 || len(fake.cleaned) != 1 {
		t.Errorf("se reviso hace poco: %v %v", fake.verified, fake.cleaned)
	}

	fake.verifyErr = i18n.NewError(backup.CodeDamaged, nil)
	if job := backupJob(t, c, "POST", checkURL, "failed", nil); errorCode(job) != backup.CodeDamaged || !fake.verified[0] {
		t.Errorf("got %v", job)
	}
	if _, body := c.do("GET", "/api/instances/mia/backups", nil); body["damaged"] != true || body["checked"] == nil {
		t.Errorf("got %v", body)
	}
	job := backupJob(t, c, "POST", "/api/instances/mia/backups", "succeeded", nil)
	if warning, _ := job["warning"].(map[string]any); warning["code"] != backup.CodeDamaged || len(fake.cleaned) != 1 {
		t.Errorf("con datos danados se avisa y no se borran las viejas: %v", job)
	}

	installs := 0
	panel.ops.install = func(string, service.InstallRequest, string) (*instance.InstanceMeta, error) {
		installs++
		return &instance.InstanceMeta{}, nil
	}
	job = backupJob(t, c, "POST", "/api/instances/mia/install", "failed", map[string]any{"loaderType": "paper"})
	if errorCode(job) != codeBackupBeforeInstall || installs != 0 {
		t.Errorf("sin una copia confiable no se instala: %v", job)
	}

	other := c.user("ana", map[string]any{"mia": c.role("Copias", permBackups)})
	if status, _ := other.do("POST", checkURL, nil); status != http.StatusForbidden {
		t.Errorf("got %d", status)
	}
}

func TestBackupsAreCheckedOnceADay(t *testing.T) {
	panel, _, c, fake := withBackups(t)
	fake.check.Time = time.Now().Add(-25 * time.Hour)
	checked := make(chan bool, 1)
	notify := panel.jobs.notify
	panel.jobs.notify = func(job Job) {
		notify(job)
		if job.Kind == "backup-check-auto" && job.State == jobSucceeded {
			checked <- true
		}
	}
	backupJob(t, c, "POST", "/api/instances/mia/backups", "succeeded", nil)
	select {
	case <-checked:
	case <-time.After(5 * time.Second):
		t.Fatal("no se reviso")
	}
	if !slices.Equal(fake.verified, []bool{false}) {
		t.Errorf("got %v", fake.verified)
	}
}
