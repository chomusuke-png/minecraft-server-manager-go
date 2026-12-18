package supervisor

import (
	"os"

	"minecraft-manager/internal/backup"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/mods"
	"minecraft-manager/internal/ngrok"
	"minecraft-manager/internal/playit"
	"minecraft-manager/internal/properties"
)

// defaultPrepare es el mantenimiento que el CLI hace antes de cada arranque:
// deshabilitar los mods de cliente y respaldar el mundo
func defaultPrepare(s *Supervisor, name, dir string, meta *instance.InstanceMeta) {
	if disabled := mods.DisableClientMods(dir); disabled > 0 {
		s.emit(name, CodeModsDisabled, i18n.Params{"count": disabled})
	}

	cfg := s.store.Get()
	keepMin := cfg.BackupKeepMin
	if meta.BackupKeepMin > 0 {
		keepMin = meta.BackupKeepMin
	}
	manager := backup.New(dir, name, cfg.BackupRetentionDays, keepMin)
	file, err := manager.Create()
	switch {
	case err != nil:
		s.emit(name, CodeBackupFailed, i18n.Params{"error": err})
	case file != "":
		s.emit(name, CodeBackupCreated, i18n.Params{"file": file})
	}
}

// tunnelOps lanza y cierra los tuneles. va aparte para que los tests no
// lancen procesos de verdad
type tunnelOps struct {
	exists        func(path string) bool
	acquirePlayit func() error
	releasePlayit func()
	startNgrok    func(dir string, port int) (address string, stop func(), err error)
}

func defaultTunnels(s *Supervisor) tunnelOps {
	return tunnelOps{
		exists: func(path string) bool {
			_, err := os.Stat(path)
			return err == nil
		},
		acquirePlayit: func() error { return playit.Acquire(s.store.Get()) },
		releasePlayit: playit.Release,
		startNgrok: func(dir string, port int) (string, func(), error) {
			cfg := s.store.Get()
			tunnel, err := ngrok.Start(dir, cfg.NgrokPath, cfg.NgrokAuthToken, port)
			if err != nil {
				return "", nil, err
			}
			return tunnel.PublicURL, tunnel.Stop, nil
		},
	}
}

// startTunnel levanta el tunel de la instancia y devuelve como cerrarlo. si no
// se puede, avisa con un evento y el servidor sigue solo en la red local, igual
// que en el CLI
func (s *Supervisor) startTunnel(srv *server, provider string) func() {
	noop := func() {}
	cfg := s.store.Get()

	switch provider {
	case "none":
		return noop

	case "ngrok":
		port, ok := properties.ReadPort(srv.dir)
		if !ok {
			s.emit(srv.name, CodeTunnelNoPort, i18n.Params{"provider": "ngrok"})
			return noop
		}
		if !s.tunnels.exists(cfg.NgrokPath) {
			s.emit(srv.name, CodeTunnelMissing, i18n.Params{"provider": "ngrok"})
			return noop
		}
		address, stop, err := s.tunnels.startNgrok(srv.dir, port)
		if err != nil {
			s.emit(srv.name, CodeTunnelFailed, i18n.Params{"provider": "ngrok", "error": err})
			return noop
		}
		s.setTunnel(srv, TunnelStatus{Provider: "ngrok", Address: address})
		s.emit(srv.name, CodeTunnelStarted, i18n.Params{"provider": "ngrok", "address": address})
		return func() {
			stop()
			s.setTunnel(srv, TunnelStatus{})
		}

	default:
		if !s.tunnels.exists(cfg.PlayitPath) {
			s.emit(srv.name, CodeTunnelMissing, i18n.Params{"provider": "Playit"})
			return noop
		}
		if err := s.acquirePlayit(); err != nil {
			s.emit(srv.name, CodeTunnelFailed, i18n.Params{"provider": "Playit", "error": err})
			return noop
		}
		s.setTunnel(srv, TunnelStatus{Provider: "playit"})
		s.emit(srv.name, CodeTunnelPlayit, nil)
		return func() {
			s.releasePlayit()
			s.setTunnel(srv, TunnelStatus{})
		}
	}
}

// el agente de Playit se comparte entre todas las instancias, y su registro
// cuenta clientes por proceso: con varios servidores en este mismo proceso hay
// que llevar la cuenta aca, si no se cerraria al apagar el primero
func (s *Supervisor) acquirePlayit() error {
	s.playitMu.Lock()
	defer s.playitMu.Unlock()
	if s.playitUsers == 0 {
		if err := s.tunnels.acquirePlayit(); err != nil {
			return err
		}
	}
	s.playitUsers++
	return nil
}

func (s *Supervisor) releasePlayit() {
	s.playitMu.Lock()
	defer s.playitMu.Unlock()
	s.playitUsers--
	if s.playitUsers == 0 {
		s.tunnels.releasePlayit()
	}
}

func (s *Supervisor) setTunnel(srv *server, tunnel TunnelStatus) {
	s.mu.Lock()
	srv.tunnel = tunnel
	s.mu.Unlock()
}
