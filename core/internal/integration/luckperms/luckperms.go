// Package luckperms maneja LuckPerms, que reparte permisos en grupos. los
// cambios se le mandan como comandos por la consola, y los datos se leen de una
// exportacion que el mismo escribe: asi da igual en que idioma conteste y donde
// guarde lo suyo
package luckperms

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"embed"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/integration"
	"minecraft-manager/internal/supervisor"
	"minecraft-manager/internal/world"
)

const id = "luckperms"

//go:embed locales/*.json
var texts embed.FS

func init() { i18n.Register(id, texts) }

const (
	CodeInvalid       = "luckperms.invalid"
	CodeNoAnswer      = "luckperms.no_answer"
	CodeNotApplied    = "luckperms.not_applied"
	CodePlayerUnknown = "luckperms.player_unknown"
	CodeEditorFailed  = "luckperms.editor_failed"
)

// defaultGroup es el que tienen todos, y no se puede borrar
const defaultGroup = "default"

// durations son las que ofrece el panel. vacia es para siempre
var durations = []string{"", "7d", "30d"}

var (
	// van adentro de un comando: sin espacios ni comillas
	newGroupName   = regexp.MustCompile(`^[a-z0-9_-]{1,36}$`)
	groupName      = regexp.MustCompile(`^[^\s"'\x00-\x1f]{1,36}$`)
	permissionName = regexp.MustCompile(`^[^\s"'\x00-\x1f]{1,200}$`)
	playerName     = regexp.MustCompile(`^[.*]?[A-Za-z0-9_]{1,16}$`)
	playerID       = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	sessionID      = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)
)

// LuckPerms implementa integration.Integration
type LuckPerms struct {
	finder integration.Finder
	// cuanto se espera a que empiece la exportacion, a que termine, y la
	// direccion del editor
	startTimeout, exportTimeout, editorTimeout time.Duration

	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

func New() *LuckPerms {
	return &LuckPerms{
		finder:       integration.Finder{Plugin: "luckperms", Mod: "luckperms"},
		startTimeout: 10 * time.Second, exportTimeout: time.Minute, editorTimeout: 30 * time.Second,
		locks: map[string]*sync.Mutex{},
	}
}

func (*LuckPerms) ID() string { return id }

func (*LuckPerms) Errors() map[string]int {
	return map[string]int{
		CodeInvalid:       http.StatusBadRequest,
		CodeNoAnswer:      http.StatusBadGateway,
		CodeNotApplied:    http.StatusConflict,
		CodePlayerUnknown: http.StatusNotFound,
		CodeEditorFailed:  http.StatusBadGateway,
	}
}

func (l *LuckPerms) Jar(instanceDir string) string { return l.finder.Find(instanceDir).Jar }

func (*LuckPerms) Watch(string, string) *integration.Alert { return nil }

type State struct {
	Running bool     `json:"running"`
	Groups  []Group  `json:"groups"`
	Players []Player `json:"players"`
}

type Group struct {
	Name        string       `json:"name"`
	Weight      int          `json:"weight"`
	Parents     []string     `json:"parents"`
	Permissions []Permission `json:"permissions"`
	Members     int          `json:"members"`
}

// Limits es cuando vale algo: hasta que fecha, y si es solo en algun mundo o
// servidor. eso ultimo no se cambia desde el panel
type Limits struct {
	Expires int64 `json:"expires,omitempty"`
	Scoped  bool  `json:"scoped,omitempty"`
}

type Permission struct {
	Key   string `json:"key"`
	Value bool   `json:"value"`
	Limits
}

type Player struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Online bool         `json:"online"`
	Groups []Membership `json:"groups"`
}

type Membership struct {
	Name string `json:"name"`
	Limits
}

func (l *LuckPerms) State(target integration.Target) (any, error) {
	defer l.lock(target.Name)()
	return l.read(target)
}

// lock deja de a una cosa por vez en cada instancia
func (l *LuckPerms) lock(name string) func() {
	l.mu.Lock()
	lock := l.locks[name]
	if lock == nil {
		lock = &sync.Mutex{}
		l.locks[name] = lock
	}
	l.mu.Unlock()
	lock.Lock()
	return lock.Unlock
}

func (l *LuckPerms) read(target integration.Target) (State, error) {
	if target.Servers.Status(target.Name).State != supervisor.StateRunning {
		return State{Groups: []Group{}, Players: []Player{}}, nil
	}
	data, err := l.export(target)
	if err != nil {
		return State{}, err
	}
	return data.state(target), nil
}

func (l *LuckPerms) Run(target integration.Target, action string, input json.RawMessage) (any, error) {
	var body struct {
		Group      string `json:"group"`
		Permission string `json:"permission"`
		Value      bool   `json:"value"`
		// un UUID, o el nombre de alguien que no esta en la lista
		Player    string `json:"player"`
		Duration  string `json:"duration"`
		Temporary bool   `json:"temporary"`
		Session   string `json:"session"`
	}
	if input != nil {
		if err := json.Unmarshal(input, &body); err != nil {
			return nil, i18n.NewError(CodeInvalid, nil)
		}
	}
	invalid := i18n.NewError(CodeInvalid, nil)

	defer l.lock(target.Name)()
	switch action {
	case "editor":
		return l.openEditor(target)
	case "editor-status":
		return waiting(target.Servers.Logs(target.Name, 0)), nil
	case "trust":
		if !sessionID.MatchString(body.Session) {
			return nil, invalid
		}
		return struct{}{}, target.Servers.Send(target.Name, "lp trusteditor "+body.Session)
	case "create-group":
		if !newGroupName.MatchString(body.Group) {
			return nil, invalid
		}
		return l.change(target, "lp creategroup "+body.Group, func(data exported) bool { return data.hasGroup(body.Group) })
	}

	if !groupName.MatchString(body.Group) {
		return nil, invalid
	}
	inherit := "group." + body.Group
	switch action {
	case "delete-group":
		if strings.EqualFold(body.Group, defaultGroup) {
			return nil, invalid
		}
		// sin la opcion, los jugadores quedan anotados en un grupo que no existe y
		// vuelven a entrar si se crea otro igual
		return l.change(target, "lp deletegroup "+body.Group+" --update-parent-lists", func(data exported) bool { return !data.hasGroup(body.Group) })
	case "set-permission", "unset-permission":
		if !permissionName.MatchString(body.Permission) {
			return nil, invalid
		}
		command := "lp group " + body.Group + " permission "
		if action == "set-permission" {
			return l.change(target, command+"set "+body.Permission+" "+strconv.FormatBool(body.Value), func(data exported) bool {
				return has(data.Groups[strings.ToLower(body.Group)].Nodes, body.Permission, func(node node) bool { return node.Value == body.Value })
			})
		}
		verb := "unset "
		if body.Temporary {
			verb = "unsettemp "
		}
		return l.change(target, command+verb+body.Permission, func(data exported) bool {
			return data.hasGroup(body.Group) && !has(data.Groups[strings.ToLower(body.Group)].Nodes, body.Permission, func(node node) bool { return node.is(body.Temporary) })
		})
	case "add-player", "remove-player":
		if !playerName.MatchString(body.Player) && !playerID.MatchString(body.Player) || !slices.Contains(durations, body.Duration) {
			return nil, invalid
		}
		player := body.Player
		// LuckPerms solo conoce por su nombre a los que entraron con el instalado
		for id, name := range world.KnownNames(target.Dir) {
			if strings.EqualFold(name, player) && playerID.MatchString(id) {
				player = id
				break
			}
		}
		command := "lp user " + player + " parent "
		if action == "add-player" {
			verb, end := "add ", ""
			if body.Duration != "" {
				verb, end = "addtemp ", " "+body.Duration
			}
			state, err := l.change(target, command+verb+body.Group+end, func(data exported) bool {
				return has(data.user(player), inherit, func(node node) bool { return node.Value })
			})
			if err != nil && i18nCode(err) == CodeNotApplied && !playerID.MatchString(player) {
				return nil, i18n.NewError(CodePlayerUnknown, i18n.Params{"name": body.Player})
			}
			return state, err
		}
		verb := "remove "
		if body.Temporary {
			verb = "removetemp "
		}
		return l.change(target, command+verb+body.Group, func(data exported) bool {
			return !has(data.user(player), inherit, func(node node) bool { return node.is(body.Temporary) })
		})
	}
	return nil, invalid
}

func i18nCode(err error) string {
	if translatable, ok := err.(*i18n.Error); ok {
		return translatable.Code
	}
	return ""
}

// change manda un comando y vuelve a leer todo para ver si lo hizo. LuckPerms
// atiende los comandos en orden, asi que la exportacion ya sale con el cambio
func (l *LuckPerms) change(target integration.Target, command string, done func(exported) bool) (any, error) {
	if err := target.Servers.Send(target.Name, command); err != nil {
		return nil, err
	}
	data, err := l.export(target)
	if err != nil {
		return nil, err
	}
	if !done(data) {
		return nil, i18n.NewError(CodeNotApplied, nil)
	}
	return data.state(target), nil
}

// dataDirs son las carpetas de LuckPerms: como plugin, en Forge y NeoForge, y en
// Fabric
var dataDirs = []string{filepath.Join("plugins", "LuckPerms"), filepath.Join("config", "luckperms"), filepath.Join("mods", "luckperms")}

const exportPrefix = "msm-"

// export le pide a LuckPerms todos sus datos y borra el archivo que deja
func (l *LuckPerms) export(target integration.Target) (exported, error) {
	cleanExports(target.Dir)
	name := exportPrefix + strings.ToLower(rand.Text()[:12])
	if err := target.Servers.Send(target.Name, "lp export "+name); err != nil {
		return exported{}, err
	}
	started := time.Now()
	for {
		path := findExport(target.Dir, name+".json.gz")
		if path != "" {
			// lo crea vacio y lo llena al final
			if data, ok := readExport(path); ok {
				// un momento despues de escribirlo todavia no acepta otra
				time.Sleep(100 * time.Millisecond)
				_ = os.Remove(path)
				return data, nil
			}
		}
		if waited := time.Since(started); waited > l.exportTimeout || path == "" && waited > l.startTimeout {
			if path != "" {
				_ = os.Remove(path)
			}
			return exported{}, i18n.NewError(CodeNoAnswer, nil)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func findExport(instanceDir, file string) string {
	for _, dir := range dataDirs {
		path := filepath.Join(instanceDir, dir, file)
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

// cleanExports borra las que quedaron porque tardaron demasiado
func cleanExports(instanceDir string) {
	for _, dir := range dataDirs {
		left, _ := filepath.Glob(filepath.Join(instanceDir, dir, exportPrefix+"*.json.gz"))
		for _, path := range left {
			_ = os.Remove(path)
		}
	}
}

func readExport(path string) (data exported, ok bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return data, false
	}
	unzipped, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return data, false
	}
	return data, json.NewDecoder(unzipped).Decode(&data) == nil
}

type exported struct {
	Groups map[string]holder `json:"groups"`
	Users  map[string]holder `json:"users"`
}

type holder struct {
	Username string `json:"username"`
	Nodes    []node `json:"nodes"`
}

type node struct {
	Type    string          `json:"type"`
	Key     string          `json:"key"`
	Value   bool            `json:"value"`
	Expiry  int64           `json:"expiry"`
	Context json.RawMessage `json:"context"`
}

func (n node) limits() Limits { return Limits{Expires: n.Expiry, Scoped: len(n.Context) > 0} }

// is es si es el que quita un comando, que no toca los de un mundo o servidor
func (n node) is(temporary bool) bool { return n.Expiry > 0 == temporary && len(n.Context) == 0 }

func has(nodes []node, key string, match func(node) bool) bool {
	return slices.ContainsFunc(nodes, func(node node) bool { return strings.EqualFold(node.Key, key) && match(node) })
}

func (e exported) hasGroup(name string) bool {
	_, ok := e.Groups[strings.ToLower(name)]
	return ok
}

// user son los nodos de un jugador, por su UUID o por su nombre
func (e exported) user(player string) []node {
	if found, ok := e.Users[player]; ok {
		return found.Nodes
	}
	for _, found := range e.Users {
		if strings.EqualFold(found.Username, player) {
			return found.Nodes
		}
	}
	return nil
}

// parents son los grupos que dan unos nodos, sin los que ya se borraron
func (e exported) parents(nodes []node) []Membership {
	found := []Membership{}
	for _, node := range nodes {
		if name, ok := strings.CutPrefix(node.Key, "group."); ok && node.Type == "inheritance" && node.Value && e.hasGroup(name) {
			found = append(found, Membership{Name: name, Limits: node.limits()})
		}
	}
	slices.SortFunc(found, func(a, b Membership) int { return strings.Compare(a.Name, b.Name) })
	return found
}

func (e exported) state(target integration.Target) State {
	state := State{Running: true, Groups: []Group{}, Players: []Player{}}
	members := map[string]int{}

	names := world.KnownNames(target.Dir)
	for id, user := range e.Users {
		if names[id] == "" {
			names[id] = user.Username
		}
	}
	online := target.Servers.Status(target.Name).Players
	for id, name := range names {
		if !playerID.MatchString(id) {
			continue
		}
		if name == "" {
			name = id
		}
		player := Player{ID: id, Name: name, Groups: []Membership{}, Online: slices.ContainsFunc(online, func(other string) bool { return strings.EqualFold(other, name) })}
		counted := map[string]bool{}
		for _, group := range e.parents(e.Users[id].Nodes) {
			if group.Name == defaultGroup {
				continue
			}
			player.Groups = append(player.Groups, group)
			if !counted[group.Name] {
				counted[group.Name] = true
				members[group.Name]++
			}
		}
		if len(player.Groups) == 0 {
			members[defaultGroup]++
		}
		state.Players = append(state.Players, player)
	}
	slices.SortFunc(state.Players, func(a, b Player) int {
		if a.Online != b.Online {
			if a.Online {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})

	for name, group := range e.Groups {
		found := Group{Name: name, Parents: []string{}, Permissions: []Permission{}, Members: members[name]}
		for _, parent := range e.parents(group.Nodes) {
			if !slices.Contains(found.Parents, parent.Name) {
				found.Parents = append(found.Parents, parent.Name)
			}
		}
		for _, node := range group.Nodes {
			switch node.Type {
			case "weight":
				weight, _ := strconv.Atoi(strings.TrimPrefix(node.Key, "weight."))
				found.Weight = max(found.Weight, weight)
			case "permission", "regex_permission":
				found.Permissions = append(found.Permissions, Permission{Key: node.Key, Value: node.Value, Limits: node.limits()})
			}
		}
		slices.SortFunc(found.Permissions, func(a, b Permission) int { return strings.Compare(a.Key, b.Key) })
		state.Groups = append(state.Groups, found)
	}
	slices.SortFunc(state.Groups, func(a, b Group) int {
		if a.Weight != b.Weight {
			return b.Weight - a.Weight
		}
		return strings.Compare(a.Name, b.Name)
	})
	return state
}

// Editor es la direccion del editor web, que LuckPerms acaba de crear
type Editor struct {
	URL string `json:"url"`
}

var (
	editorURL    = regexp.MustCompile(`^https?://\S+$`)
	trustCommand = regexp.MustCompile(`^[^<>]*/\S+ trusteditor ([A-Za-z0-9_-]{1,40})\b`)
)

const trustEcho = "> lp trusteditor "

func (l *LuckPerms) openEditor(target integration.Target) (Editor, error) {
	last := integration.LastSeq(target)
	if err := target.Servers.Send(target.Name, "lp editor"); err != nil {
		return Editor{}, err
	}
	for deadline := time.Now().Add(l.editorTimeout); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		for _, line := range target.Servers.Logs(target.Name, last) {
			last = line.Seq
			if text := integration.Message(line.Text); editorURL.MatchString(text) {
				return Editor{URL: text}, nil
			}
		}
	}
	return Editor{}, i18n.NewError(CodeEditorFailed, nil)
}

// Waiting es un navegador que abrio el editor y en el que LuckPerms todavia no
// confia. sin eso, lo que se guarda ahi no llega al servidor
type Waiting struct {
	Session string `json:"session"`
	Browser string `json:"browser"`
}

func waiting(lines []supervisor.Line) Waiting {
	var found Waiting
	previous := ""
	for _, line := range lines {
		text := strings.TrimSpace(supervisor.PlainText(line.Text))
		if strings.HasPrefix(text, "> lp editor") || found.Session != "" && text == trustEcho+found.Session {
			found = Waiting{}
		} else if match := trustCommand.FindStringSubmatch(integration.Message(line.Text)); match != nil {
			found = Waiting{Session: match[1], Browser: browserOf(previous, match[1])}
		}
		previous = text
	}
	return found
}

// browserOf lee "(session id = abc, browser = Chrome on Windows 10)" sin mirar
// las palabras, porque LuckPerms habla varios idiomas
func browserOf(line, session string) string {
	_, rest, ok := strings.Cut(line, session)
	if !ok {
		return ""
	}
	_, browser, _ := strings.Cut(rest, "=")
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(browser), ")"))
}
