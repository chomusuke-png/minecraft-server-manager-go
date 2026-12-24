package web

import (
	"context"
	"net/http"
	"slices"

	"minecraft-manager/internal/i18n"
)

type permission string

const (
	permView permission = "instance.view"

	permStart       permission = "server.start"
	permStop        permission = "server.stop"
	permRestart     permission = "server.restart"
	permStats       permission = "stats.view"
	permConsoleRead permission = "console.read"
	permConsoleSend permission = "console.send"
	// permPlayers no incluye dar op, que equivale a mandar comandos
	permPlayers    permission = "players.manage"
	permSettings   permission = "instance.settings"
	permTunnel     permission = "instance.tunnel"
	permProperties permission = "properties.edit"
	permInstall    permission = "instance.install"
	// permAddons deja correr codigo en esta maquina: un plugin puede hacer
	// cualquier cosa que pueda hacer el programa
	permAddons permission = "addons.manage"
	// permFiles muestra toda la carpeta, con lo que tenga adentro: la consola en
	// logs/ y las claves de server.properties
	permFiles permission = "files.view"
	// permEditFiles permite dejar un plugin, asi que tambien corre codigo
	permEditFiles permission = "files.manage"
	// permWorlds alcanza para cambiar todo lo que ven los jugadores, pero un mundo
	// no puede llamarse como una carpeta de la que el servidor carga codigo
	permWorlds  permission = "worlds.manage"
	permBackups permission = "backups.create"
	permRestore permission = "backups.manage"
	permTasks   permission = "tasks.manage"
	permDelete  permission = "instance.delete"
)

type permissionInfo struct {
	ID permission `json:"id"`
	// sin este otro no se podria usar, asi que viene incluido
	Requires permission `json:"requires,omitempty"`
	RunsCode bool       `json:"runsCode,omitempty"`
}

var grantable = []permissionInfo{
	{ID: permStart},
	{ID: permStop},
	{ID: permRestart},
	{ID: permStats},
	{ID: permConsoleRead},
	{ID: permConsoleSend, Requires: permConsoleRead},
	{ID: permPlayers, Requires: permStats},
	{ID: permSettings},
	{ID: permTunnel},
	{ID: permProperties},
	{ID: permInstall},
	{ID: permAddons, RunsCode: true},
	{ID: permFiles},
	{ID: permEditFiles, Requires: permFiles, RunsCode: true},
	{ID: permWorlds},
	{ID: permBackups},
	{ID: permRestore, Requires: permBackups},
	{ID: permTasks},
	{ID: permDelete},
}

var allPermissions = withView(grantable)

func withView(infos []permissionInfo) []permission {
	all := []permission{permView}
	for _, info := range infos {
		all = append(all, info.ID)
	}
	return all
}

type identity struct {
	username   string
	admin      bool
	mustChange bool
	instances  map[string][]permission
}

func (id identity) permissions(instance string) []permission {
	if id.admin {
		return allPermissions
	}
	return id.instances[instance]
}

func (id identity) can(instance string, wanted permission) bool {
	return slices.Contains(id.permissions(instance), wanted)
}

type identityKey struct{}

func who(r *http.Request) identity {
	id, _ := r.Context().Value(identityKey{}).(identity)
	return id
}

type access struct {
	level      accessLevel
	permission permission
}

type accessLevel int

const (
	accessPublic accessLevel = iota
	accessSelf
	accessUser
	accessInstance
	accessAdmin
)

var (
	public = access{level: accessPublic}
	self   = access{level: accessSelf}
	member = access{level: accessUser}
	admin  = access{level: accessAdmin}
)

func on(wanted permission) access {
	return access{level: accessInstance, permission: wanted}
}

func (s *Server) guard(rule access, next http.HandlerFunc) http.HandlerFunc {
	if rule.level == accessPublic {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := s.auth.sessionFor(r)
		if !ok {
			writeError(w, r, i18n.NewError(codeAuthRequired, nil))
			return
		}
		if err := rule.check(id, r.PathValue("name")); err != nil {
			writeError(w, r, err)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), identityKey{}, id)))
	}
}

func (rule access) check(id identity, instance string) error {
	if id.mustChange && rule.level != accessSelf {
		return i18n.NewError(codePasswordChangeRequired, nil)
	}
	switch rule.level {
	case accessSelf, accessUser:
		return nil
	case accessInstance:
		if id.can(instance, rule.permission) {
			return nil
		}
		if !id.can(instance, permView) {
			// se responde igual que si no existiera, para no revelar que existe
			return i18n.NewError("instance.not_found", i18n.Params{"name": instance})
		}
	case accessAdmin:
		if id.admin {
			return nil
		}
	}
	return i18n.NewError(codeForbidden, nil)
}
