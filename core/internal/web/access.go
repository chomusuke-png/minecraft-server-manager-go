package web

import (
	"context"
	"net/http"
	"slices"

	"minecraft-manager/internal/i18n"
)

// permission es algo que un usuario puede hacer sobre una instancia. los
// administradores los tienen todos en todas
type permission string

const (
	// permView lo da cualquier rol: ver que la instancia existe, si esta
	// encendida y su direccion. no se elige
	permView permission = "instance.view"

	permStart   permission = "server.start"
	permStop    permission = "server.stop"
	permRestart permission = "server.restart"
	// permStats son los jugadores, el consumo y los eventos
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
	permBackups   permission = "backups.create"
	// permRestore tambien borra copias
	permRestore permission = "backups.manage"
	// permTasks deja programar solo lo que ya puede hacer a mano
	permTasks  permission = "tasks.manage"
	permDelete permission = "instance.delete"
)

// permissionInfo es un permiso como se ofrece al armar un rol
type permissionInfo struct {
	ID permission `json:"id"`
	// sin este otro no se podria usar, asi que viene incluido
	Requires permission `json:"requires,omitempty"`
	// equivale a darle el control de esta maquina
	RunsCode bool `json:"runsCode,omitempty"`
}

// grantable son los permisos que puede llevar un rol, en el orden del panel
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
	{ID: permBackups},
	{ID: permRestore, Requires: permBackups},
	{ID: permTasks},
	{ID: permDelete},
}

// allPermissions es lo que tiene un administrador
var allPermissions = withView(grantable)

func withView(infos []permissionInfo) []permission {
	all := []permission{permView}
	for _, info := range infos {
		all = append(all, info.ID)
	}
	return all
}

// identity es quien hace la request, con los permisos que tenia al empezarla
type identity struct {
	username   string
	admin      bool
	mustChange bool
	instances  map[string][]permission
}

// permissions son los permisos sobre una instancia, vacio si no tiene acceso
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

// who es el usuario de una request que ya paso por access
func who(r *http.Request) identity {
	id, _ := r.Context().Value(identityKey{}).(identity)
	return id
}

// access dice quien puede usar una ruta
type access struct {
	level accessLevel
	// solo con accessInstance: lo que hay que poder hacer en {name}
	permission permission
}

type accessLevel int

const (
	accessPublic accessLevel = iota
	// accessSelf es la cuenta propia: sirve aunque falte cambiar la contraseña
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

// guard revisa la sesion y los permisos antes de pasarle la request al handler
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
