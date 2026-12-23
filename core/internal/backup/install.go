package backup

import (
	"archive/zip"
	"compress/bzip2"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"minecraft-manager/internal/httpx"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/logx"
)

// la version va fija junto con sus checksums: asi nadie puede cambiar el
// programa que lee los mundos, y una version nueva no rompe nada de sorpresa
const resticVersion = "0.20.0"

var resticSHA256 = map[string]string{
	"windows_amd64.zip": "bba9061c3dce081701ab353ec8cb73a78be73b71a538aad560f2d1067602b7fe",
	"linux_amd64.bz2":   "0ccd9fa7885074a24603b051e01bf9bd8b5e45d6a1791e9d9887e9e9372107f7",
	"linux_arm64.bz2":   "1188daded239bccb5952a01d2ad33e77a0d3dc34f9d9fc1e7fdda618d44938ef",
}

// BinaryName es como se llama restic en este sistema
func BinaryName() string {
	if runtime.GOOS == "windows" {
		return "restic.exe"
	}
	return "restic"
}

// una descarga a la vez, aunque la pidan varias instancias
var installing sync.Mutex

// Install baja restic de su pagina de GitHub, si todavia no esta en path
func Install(path string) error {
	installing.Lock()
	defer installing.Unlock()
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	extension := ".bz2"
	if runtime.GOOS == "windows" {
		extension = ".zip"
	}
	asset := runtime.GOOS + "_" + runtime.GOARCH + extension
	checksum, ok := resticSHA256[asset]
	if !ok {
		return i18n.Errorf("no hay descarga de restic para %s/%s", runtime.GOOS, runtime.GOARCH)
	}

	temp, err := os.MkdirTemp(filepath.Dir(path), ".restic-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)

	logx.Info("Descargando restic, el programa que guarda los backups...")
	archive := filepath.Join(temp, "restic"+extension)
	url := "https://github.com/restic/restic/releases/download/v" + resticVersion + "/restic_" + resticVersion + "_" + asset
	if err := httpx.DownloadVerified(url, archive, "sha256", checksum); err != nil {
		return err
	}
	binary := filepath.Join(temp, BinaryName())
	if err := extract(archive, binary); err != nil {
		return err
	}
	// recien al final toma su nombre: un corte no deja uno a medias
	return os.Rename(binary, path)
}

func extract(archive, destination string) error {
	var source io.Reader
	if strings.HasSuffix(archive, ".zip") {
		reader, err := zip.OpenReader(archive)
		if err != nil {
			return err
		}
		defer reader.Close()
		if len(reader.File) == 0 {
			return i18n.Errorf("zip vacío")
		}
		file, err := reader.File[0].Open()
		if err != nil {
			return err
		}
		defer file.Close()
		source = file
	} else {
		file, err := os.Open(archive)
		if err != nil {
			return err
		}
		defer file.Close()
		source = bzip2.NewReader(file)
	}

	out, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, source)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return err
}
