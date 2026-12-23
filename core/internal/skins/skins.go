// Package skins consigue la cabeza de un jugador desde su skin: la que tenga
// puesta con SkinsRestorer, o la de su cuenta en los servidores de Mojang
package skins

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/draw"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"minecraft-manager/internal/httpx"
	"minecraft-manager/internal/i18n"
)

const (
	defaultProfiles = "https://api.mojang.com/users/profiles/minecraft/"
	defaultSessions = "https://sessionserver.mojang.com/session/minecraft/profile/"
	defaultTextures = "https://textures.minecraft.net/texture/"

	maxSkinBytes = 256 << 10

	// Mojang limita cuantas consultas acepta por minuto
	maxAtOnce = 4
	cacheAge  = time.Hour
	// si no contesto, se vuelve a probar pronto
	errorAge  = time.Minute
	cacheSize = 1000
)

// ErrNoHead es que no hay una cuenta de Java con ese nombre
var ErrNoHead = httpx.ErrNotFound

// los de Bedrock llevan un prefijo, y no tienen cuenta en estos servidores
var javaName = regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`)

type Client struct {
	Profiles, Sessions, Textures string

	http  *http.Client
	slots chan struct{}

	mu    sync.Mutex
	heads map[string]*head
}

type head struct {
	// se tiene mientras se busca, para no pedir dos veces la misma
	mu    sync.Mutex
	until time.Time
	png   []byte
	err   error
}

func New() *Client {
	return &Client{
		Profiles: defaultProfiles, Sessions: defaultSessions, Textures: defaultTextures,
		http: &http.Client{Timeout: 10 * time.Second}, slots: make(chan struct{}, maxAtOnce), heads: map[string]*head{},
	}
}

// Head es la cara del jugador en un PNG de 8x8, con lo que lleve encima. en
// serverDir se busca primero la que tenga puesta con SkinsRestorer
func (c *Client) Head(serverDir, name string) ([]byte, error) {
	if texture := RestoredSkin(serverDir, name); texture != "" {
		return c.remember("texture:"+texture, func() ([]byte, error) { return c.fromTexture(texture) })
	}
	if !javaName.MatchString(name) {
		return nil, ErrNoHead
	}
	return c.remember("name:"+strings.ToLower(name), func() ([]byte, error) { return c.fromAccount(name) })
}

// Name es el nombre que tiene ahora la cuenta con ese UUID
func (c *Client) Name(id string) (string, error) {
	name, err := c.remember("id:"+id, func() ([]byte, error) {
		var profile struct {
			Name string `json:"name"`
		}
		if err := c.getJSON(c.Sessions+url.PathEscape(strings.ReplaceAll(id, "-", "")), &profile); err != nil {
			return nil, err
		}
		if !javaName.MatchString(profile.Name) {
			return nil, ErrNoHead
		}
		return []byte(profile.Name), nil
	})
	return string(name), err
}

// remember da lo que tenga guardado, o lo busca
func (c *Client) remember(key string, fetch func() ([]byte, error)) ([]byte, error) {
	c.mu.Lock()
	entry := c.heads[key]
	if entry == nil {
		if len(c.heads) >= cacheSize {
			c.heads = map[string]*head{}
		}
		entry = &head{}
		c.heads[key] = entry
	}
	c.mu.Unlock()

	entry.mu.Lock()
	defer entry.mu.Unlock()
	if time.Now().Before(entry.until) {
		return entry.png, entry.err
	}
	c.slots <- struct{}{}
	defer func() { <-c.slots }()
	entry.png, entry.err = fetch()
	age := cacheAge
	if entry.err != nil && entry.err != ErrNoHead {
		age = errorAge
	}
	entry.until = time.Now().Add(age)
	return entry.png, entry.err
}

// fromAccount busca la skin de la cuenta que tiene ese nombre
func (c *Client) fromAccount(name string) ([]byte, error) {
	var account struct {
		ID string `json:"id"`
	}
	if err := c.getJSON(c.Profiles+url.PathEscape(name), &account); err != nil {
		return nil, err
	}
	var profile struct {
		Properties []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"properties"`
	}
	if err := c.getJSON(c.Sessions+url.PathEscape(account.ID), &profile); err != nil {
		return nil, err
	}
	for _, property := range profile.Properties {
		if property.Name != "textures" {
			continue
		}
		texture, err := textureOf(property.Value)
		if err != nil {
			return nil, err
		}
		return c.fromTexture(texture)
	}
	return nil, ErrNoHead
}

func (c *Client) fromTexture(texture string) ([]byte, error) {
	skin, err := c.get(c.Textures + texture)
	if err != nil {
		return nil, err
	}
	return crop(skin)
}

var textureID = regexp.MustCompile(`^[0-9a-f]{1,128}$`)

// textureOf saca la textura de la propiedad "textures" de un perfil. viene con
// http y la direccion entera: solo se toma el nombre, para pedirla siempre al
// mismo sitio y con https
func textureOf(value string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return "", err
	}
	var textures struct {
		Textures struct {
			Skin struct {
				URL string `json:"url"`
			} `json:"SKIN"`
		} `json:"textures"`
	}
	if err := json.Unmarshal(data, &textures); err != nil {
		return "", err
	}
	address := textures.Textures.Skin.URL
	texture := address[strings.LastIndex(address, "/")+1:]
	if !textureID.MatchString(texture) {
		return "", ErrNoHead
	}
	return texture, nil
}

func (c *Client) getJSON(address string, target any) error {
	data, err := c.get(address)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

func (c *Client) get(address string) ([]byte, error) {
	response, err := c.http.Get(address)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
		return io.ReadAll(io.LimitReader(response.Body, maxSkinBytes))
	case http.StatusNotFound, http.StatusNoContent:
		return nil, ErrNoHead
	}
	return nil, i18n.Errorf("la API respondió con estado %d", response.StatusCode)
}

// crop recorta la cara de una skin y le pone encima el sombrero o el pelo
func crop(skin []byte) ([]byte, error) {
	// primero la medida: decodificar una imagen enorme gastaria mucha memoria
	config, err := png.DecodeConfig(bytes.NewReader(skin))
	if err != nil {
		return nil, err
	}
	if config.Width != 64 || config.Height != 64 && config.Height != 32 {
		return nil, ErrNoHead
	}
	full, err := png.Decode(bytes.NewReader(skin))
	if err != nil {
		return nil, err
	}
	face := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	draw.Draw(face, face.Bounds(), full, image.Pt(8, 8), draw.Src)
	// en las skins viejas sin sombrero esa parte viene pintada de un color, y el
	// juego la ignora
	if config.Height == 64 || seeThrough(full, image.Rect(40, 8, 48, 16)) {
		draw.Draw(face, face.Bounds(), full, image.Pt(40, 8), draw.Over)
	}
	var out bytes.Buffer
	if err := png.Encode(&out, face); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func seeThrough(img image.Image, area image.Rectangle) bool {
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if _, _, _, alpha := img.At(x, y).RGBA(); alpha == 0 {
				return true
			}
		}
	}
	return false
}
