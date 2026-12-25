package playit

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/BurntSushi/toml"
)

var validSecret = regexp.MustCompile(`^[A-Za-z0-9]+$`)

// Secret es la clave que el agente recibio al vincularse, vacia si todavia no.
// se busca en los mismos lugares y orden que el agente, para que sea la suya
func Secret() string {
	if secret := strings.TrimSpace(os.Getenv("PLAYIT_SECRET")); validSecret.MatchString(secret) {
		return secret
	}
	for _, path := range secretPaths() {
		if data, err := os.ReadFile(path); err == nil {
			return parseSecret(string(data))
		}
	}
	return ""
}

func secretPaths() []string {
	if path := os.Getenv("PLAYIT_SECRET_PATH"); path != "" {
		return []string{path}
	}
	const name = "playit.toml"
	paths := []string{name}
	if runtime.GOOS == "linux" {
		paths = append(paths, "/etc/playit/"+name)
	}
	folder, _ := os.UserConfigDir()
	if runtime.GOOS == "windows" {
		folder = os.Getenv("LOCALAPPDATA")
	}
	if folder != "" {
		paths = append(paths, filepath.Join(folder, "playit_gg", name))
	}
	return paths
}

// puede estar sola, o como secret_key
func parseSecret(content string) string {
	secret := strings.TrimSpace(content)
	if !validSecret.MatchString(secret) {
		var file struct {
			Secret string `toml:"secret_key"`
		}
		if _, err := toml.Decode(content, &file); err != nil {
			return ""
		}
		secret = strings.TrimSpace(file.Secret)
	}
	if !validSecret.MatchString(secret) {
		return ""
	}
	return secret
}
