package supervisor

const (
	CodeInstanceNotFound  = "instance.not_found"
	CodeAlreadyRunning    = "server.already_running"
	CodeNotRunning        = "server.not_running"
	CodeNotInstalled      = "server.not_installed"
	CodePortInUse         = "server.port_in_use"
	CodeEULANotAccepted   = "server.eula_not_accepted"
	CodePropertiesMissing = "server.properties_missing"
	CodeCommandInvalid    = "server.command_invalid"
	CodeJavaMissing       = "java.missing"
	CodeJavaIncompatible  = "java.incompatible"
	CodeStarting          = "server.starting"
	CodeRunning           = "server.running"
	CodeStopping          = "server.stopping"
	CodeStopped           = "server.stopped"
	CodeKilled            = "server.killed"
	CodeCrashed           = "server.crashed"
	CodeClosedLoading     = "server.closed_loading"
	CodeRestarting        = "server.restarting"
	CodeRestartGaveUp     = "server.restart_gave_up"
	CodeStartFailed       = "server.start_failed"
	CodeJavaMismatch      = "server.java_mismatch"
	CodeTunnelStarted     = "tunnel.started"
	CodeTunnelPlayit      = "tunnel.playit_started"
	CodeTunnelDomain      = "tunnel.domain"
	CodePortOpened        = "tunnel.port_opened"
	CodePortFailed        = "tunnel.port_failed"
	CodePortShared        = "tunnel.port_shared"
	CodeTunnelMissing     = "tunnel.missing"
	CodeTunnelFailed      = "tunnel.failed"
	CodeTunnelNoPort      = "tunnel.no_port"
	CodePlayerJoined      = "player.joined"
	CodePlayerLeft        = "player.left"
	CodeModsDisabled      = "mods.disabled"
	CodeClientModDisabled = "mods.client_disabled"
	CodeClientModSuspect  = "mods.client_suspect"
)

var allCodes = []string{
	CodeInstanceNotFound, CodeAlreadyRunning, CodeNotRunning, CodeNotInstalled,
	CodePortInUse, CodeEULANotAccepted, CodePropertiesMissing, CodeCommandInvalid,
	CodeJavaMissing, CodeJavaIncompatible, CodeStarting, CodeRunning, CodeStopping,
	CodeStopped, CodeKilled, CodeCrashed, CodeClosedLoading, CodeRestarting, CodeRestartGaveUp,
	CodeStartFailed, CodeJavaMismatch, CodeTunnelStarted,
	CodeTunnelPlayit, CodeTunnelDomain, CodePortOpened, CodePortFailed, CodePortShared, CodeTunnelMissing, CodeTunnelFailed, CodeTunnelNoPort,
	CodePlayerJoined, CodePlayerLeft, CodeModsDisabled, CodeClientModDisabled, CodeClientModSuspect,
}
