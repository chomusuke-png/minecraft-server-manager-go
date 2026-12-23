package skins

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"minecraft-manager/internal/properties"
)

// los archivos de SkinsRestorer 15, con el almacenamiento que trae por defecto.
// con una base de datos no se ven desde aca
const restorerFolder = "plugins/SkinsRestorer"

// RestoredSkin es la textura que un jugador tiene puesta con SkinsRestorer.
// vacia si no uso el plugin
func RestoredSkin(serverDir, name string) string {
	folder := filepath.Join(serverDir, filepath.FromSlash(restorerFolder))
	if _, err := os.Stat(filepath.Join(folder, "players")); err != nil {
		return ""
	}
	for _, id := range playerIDs(serverDir, name) {
		var player struct {
			Skin *struct {
				Identifier string `json:"identifier"`
				Variant    string `json:"skinVariant"`
				Type       string `json:"type"`
			} `json:"skinIdentifier"`
		}
		if !readJSON(filepath.Join(folder, "players"), id+".player", &player) || player.Skin == nil {
			continue
		}
		file := ""
		switch player.Skin.Type {
		case "PLAYER":
			file = player.Skin.Identifier + ".playerskin"
		case "CUSTOM":
			file = strings.ToLower(player.Skin.Identifier) + ".customskin"
		case "URL":
			sum := sha256.Sum256([]byte(player.Skin.Identifier))
			file = hex.EncodeToString(sum[:]) + "_" + player.Skin.Variant + ".urlskin"
		}
		var skin struct {
			Value string `json:"value"`
		}
		if readJSON(filepath.Join(folder, "skins"), file, &skin) {
			if texture, err := textureOf(skin.Value); err == nil {
				return texture
			}
		}
	}
	return ""
}

func readJSON(folder, name string, target any) bool {
	// los nombres salen de otros archivos: no pueden apuntar afuera
	file, err := os.OpenInRoot(folder, name)
	if err != nil {
		return false
	}
	defer file.Close()
	return json.NewDecoder(file).Decode(target) == nil
}

// playerIDs son los UUID con que el servidor conoce a un jugador. el plugin
// guarda por UUID, y las listas del servidor dicen de quien es cada uno
func playerIDs(serverDir, name string) []string {
	var ids []string
	for _, file := range []string{"usercache.json", "ops.json", "whitelist.json", "banned-players.json"} {
		var entries []struct {
			ID   string `json:"uuid"`
			Name string `json:"name"`
		}
		if !readJSON(serverDir, file, &entries) {
			continue
		}
		for _, entry := range entries {
			if strings.EqualFold(entry.Name, name) && entry.ID != "" {
				ids = append(ids, strings.ToLower(entry.ID))
			}
		}
	}
	if online, ok := properties.Value(serverDir, "online-mode"); ok && strings.TrimSpace(online) == "false" {
		ids = append(ids, offlineID(name))
	}
	return ids
}

// offlineID es el UUID que Minecraft le inventa a un nombre cuando no revisa la
// cuenta
func offlineID(name string) string {
	sum := md5.Sum([]byte("OfflinePlayer:" + name))
	sum[6] = sum[6]&0x0f | 0x30
	sum[8] = sum[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", sum[:4], sum[4:6], sum[6:8], sum[8:10], sum[10:])
}
