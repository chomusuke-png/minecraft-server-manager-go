package downloader

import (
	"archive/zip"
	"bytes"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"

	"minecraft-manager/internal/httpx"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/logx"
)

// las texturas son de Mojang y no se pueden repartir con el programa: cada uno
// las baja de sus servidores, como hace cualquier launcher. la version queda
// fija para que un cambio de nombres en el jar no rompa la descarga
const texturesMCVersion = "1.21.11"

// una textura de bloque pesa unos cientos de bytes
const maxTextureBytes = 256 * 1024

// BlockTextures son los bloques que se pueden poner de fondo en el panel, en
// el orden en que se ofrecen
var BlockTextures = []string{
	"dirt",
	"stone",
	"cobblestone",
	"mossy_cobblestone",
	"stone_bricks",
	"mossy_stone_bricks",
	"tuff_bricks",
	"deepslate_tiles",
	"deepslate_bricks",
	"polished_blackstone_bricks",
	"bricks",
	"mud_bricks",
	"red_sandstone",
	"moss_block",
	"packed_ice",
	"oak_planks",
	"spruce_planks",
	"jungle_planks",
	"acacia_planks",
	"dark_oak_planks",
	"mangrove_planks",
	"cherry_planks",
	"crimson_planks",
	"warped_planks",
	"bookshelf",
	"prismarine_bricks",
	"dark_prismarine",
	"oxidized_copper",
	"amethyst_block",
	"netherrack",
	"red_nether_bricks",
	"warped_wart_block",
	"obsidian",
	"crying_obsidian",
	"end_stone_bricks",
	"purpur_block",
}

// FireTexture son las llamas que muestra el panel cuando algo va mal. es una
// tira con los cuadros de la animacion, uno debajo del otro
const FireTexture = "fire_0"

// allTextures es todo lo que se saca del cliente
func allTextures() []string {
	return append(slices.Clone(BlockTextures), FireTexture)
}

// TexturePath es donde queda la textura de un bloque dentro de dir
func TexturePath(dir, block string) string {
	return filepath.Join(dir, block+".png")
}

// DownloadBlockTextures baja el cliente oficial, saca de ahi las texturas que
// usa el panel y lo borra
func DownloadBlockTextures(dir string) error {
	details, err := mojangVersionDetails(texturesMCVersion)
	if err != nil {
		return err
	}
	client := details.Downloads.Client
	if client.URL == "" || client.SHA1 == "" {
		return i18n.Errorf("Mojang no publica el cliente de la %s", texturesMCVersion)
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return i18n.Errorf("error creando el directorio: %w", err)
	}

	jarPath := filepath.Join(dir, "client.jar")
	defer os.Remove(jarPath)
	logx.Info("Descargando las texturas de Minecraft %s...", texturesMCVersion)
	if err := httpx.DownloadVerified(client.URL, jarPath, "sha1", client.SHA1); err != nil {
		return err
	}
	return extractBlockTextures(jarPath, dir)
}

// extractBlockTextures lee todas antes de escribir la primera, para no dejar
// el juego a medias si falta alguna
func extractBlockTextures(jarPath, dir string) error {
	jar, err := zip.OpenReader(jarPath)
	if err != nil {
		return err
	}
	defer jar.Close()

	textures := map[string][]byte{}
	for _, block := range allTextures() {
		file, err := jar.Open("assets/minecraft/textures/block/" + block + ".png")
		if err != nil {
			return i18n.Errorf("no se encontró la textura de '%s' en el cliente: %w", block, err)
		}
		data, err := io.ReadAll(io.LimitReader(file, maxTextureBytes))
		file.Close()
		if err != nil {
			return err
		}
		if _, err := png.DecodeConfig(bytes.NewReader(data)); err != nil {
			return i18n.Errorf("la textura de '%s' no es una imagen válida: %w", block, err)
		}
		textures[block] = data
	}

	for block, data := range textures {
		if err := os.WriteFile(TexturePath(dir, block), data, 0644); err != nil {
			return err
		}
	}
	return nil
}
