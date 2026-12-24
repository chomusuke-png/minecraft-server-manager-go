package selfupdate

import (
	"minecraft-manager/internal/i18n"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"minecraft-manager/internal/httpx"
)

// es var para probar una actualizacion contra otro servidor, con -ldflags -X
var releasesAPI = "https://api.github.com/repos/chomusuke-png/BlockMachineSM/releases/latest"

type Release struct {
	Tag    string `json:"tag_name"`
	URL    string `json:"html_url"`
	Assets []struct {
		Name            string `json:"name"`
		BrowserDownload string `json:"browser_download_url"`
		Digest          string `json:"digest"`
	} `json:"assets"`
}

func FetchLatest() (*Release, error) {
	var rel Release
	if err := httpx.GetJSON(releasesAPI, &rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

func IsNewer(candidate, current string) bool {
	cMajor, cMinor, cPatch, ok := parseVersion(candidate)
	if !ok {
		return false
	}
	curMajor, curMinor, curPatch, ok := parseVersion(current)
	if !ok {
		return false
	}

	if cMajor != curMajor {
		return cMajor > curMajor
	}
	if cMinor != curMinor {
		return cMinor > curMinor
	}
	return cPatch > curPatch
}

func parseVersion(tag string) (major, minor, patch int, ok bool) {
	parts := strings.SplitN(strings.TrimPrefix(strings.TrimSpace(tag), "v"), ".", 3)
	if len(parts) != 3 {
		return 0, 0, 0, false
	}

	var err error
	if major, err = strconv.Atoi(parts[0]); err != nil {
		return 0, 0, 0, false
	}
	if minor, err = strconv.Atoi(parts[1]); err != nil {
		return 0, 0, 0, false
	}
	if patch, err = strconv.Atoi(parts[2]); err != nil {
		return 0, 0, 0, false
	}
	return major, minor, patch, true
}

func assetName() (string, error) {
	if runtime.GOARCH != "amd64" {
		return "", i18n.Errorf("no hay build automática de msm para %s/%s, compila desde el código fuente", runtime.GOOS, runtime.GOARCH)
	}

	switch runtime.GOOS {
	case "windows":
		return "msm-windows-amd64.exe", nil
	case "linux":
		return "msm-linux-amd64", nil
	default:
		return "", i18n.Errorf("autoactualización no soportada en %s", runtime.GOOS)
	}
}

// CanApply dice si este programa se puede cambiar por el del release
func CanApply(rel *Release) bool {
	if _, _, err := asset(rel); err != nil {
		return false
	}
	current, err := Executable()
	if err != nil {
		return false
	}
	// en /usr/local/bin, por ejemplo, hace falta ser root
	probe, err := os.CreateTemp(filepath.Dir(current), ".msm-update-*")
	if err != nil {
		return false
	}
	probe.Close()
	return os.Remove(probe.Name()) == nil
}

func Apply(rel *Release) error {
	path, err := Download(rel)
	if err != nil {
		return err
	}
	_, err = Install(path)
	return err
}

func Executable() (string, error) {
	current, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(current)
}

func asset(rel *Release) (url, sha256 string, err error) {
	name, err := assetName()
	if err != nil {
		return "", "", err
	}
	for _, each := range rel.Assets {
		if each.Name != name {
			continue
		}
		hex, ok := strings.CutPrefix(each.Digest, "sha256:")
		if !ok {
			return "", "", i18n.Errorf("el release %s no trae el checksum de '%s'", rel.Tag, name)
		}
		return each.BrowserDownload, hex, nil
	}
	return "", "", i18n.Errorf("el release %s no tiene un binario '%s'", rel.Tag, name)
}

func Download(rel *Release) (path string, err error) {
	url, hex, err := asset(rel)
	if err != nil {
		return "", err
	}
	current, err := Executable()
	if err != nil {
		return "", err
	}
	path = current + ".new"
	if err := httpx.DownloadVerified(url, path, "sha256", hex); err != nil {
		os.Remove(path)
		return "", err
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0755); err != nil {
			os.Remove(path)
			return "", i18n.Errorf("no se pudo marcar el binario nuevo como ejecutable: %w", err)
		}
	}
	return path, nil
}

// Install pone el binario bajado en lugar de este, y dice donde quedo el viejo
func Install(path string) (old string, err error) {
	current, err := Executable()
	if err != nil {
		return "", err
	}
	old = freeName(current + ".old")
	return old, swap(current, path, old)
}

// freeName evita el de una version que sigue abierta: Windows no deja borrarla
func freeName(path string) string {
	name := path
	for i := 2; i < 10; i++ {
		if err := os.Remove(name); err == nil || os.IsNotExist(err) {
			return name
		}
		name = path + strconv.Itoa(i)
	}
	return name
}

// Restore vuelve a la version vieja
func Restore(current, old string) error {
	broken := freeName(current + ".bad")
	var err error
	// Windows puede tardar un momento en soltar un programa que recien se cerro
	for range 20 {
		if err = swap(current, old, broken); err == nil {
			os.Remove(broken)
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return err
}

func swap(currentExe, newPath, oldPath string) error {
	os.Remove(oldPath)

	if err := os.Rename(currentExe, oldPath); err != nil {
		return i18n.Errorf("no se pudo mover el binario en uso: %w", err)
	}

	if err := os.Rename(newPath, currentExe); err != nil {
		os.Rename(oldPath, currentExe)
		return i18n.Errorf("no se pudo instalar el binario nuevo: %w", err)
	}

	return nil
}
