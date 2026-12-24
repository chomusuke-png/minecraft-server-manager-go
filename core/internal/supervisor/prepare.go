package supervisor

import (
	"os"
	"slices"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/mods"
	"minecraft-manager/internal/ngrok"
	"minecraft-manager/internal/playit"
	"minecraft-manager/internal/properties"
	"minecraft-manager/internal/upnp"
)

func defaultPrepare(s *Supervisor, name, dir string, _ *instance.InstanceMeta) {
	if disabled := mods.DisableClientMods(dir); disabled > 0 {
		s.emit(name, CodeModsDisabled, i18n.Params{"count": disabled})
	}
}

// va aparte para que los tests no lancen procesos de verdad
type tunnelOps struct {
	exists        func(path string) bool
	acquirePlayit func() error
	releasePlayit func()
	openPort      func(port int, protocol string) (shared bool, stop func(), err error)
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
		openPort: func(port int, protocol string) (bool, func(), error) {
			mapping, err := upnp.Open(port, protocol)
			if err != nil {
				return false, nil, err
			}
			return mapping.Shared, mapping.Close, nil
		},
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

// si no se puede, avisa con un evento y el servidor sigue solo en la red local,
// igual que en el CLI
func (s *Supervisor) startTunnel(srv *server, provider string, meta *instance.InstanceMeta) func() {
	noop := func() {}
	cfg := s.store.Get()

	switch provider {
	case "none":
		return noop

	case instance.DomainTunnel:
		// no hay nada que lanzar: se entra por el puerto abierto en el router
		s.setTunnel(srv, TunnelStatus{Provider: provider, Address: meta.Domain})
		s.emit(srv.name, CodeTunnelDomain, i18n.Params{"address": meta.Domain})
		closePort := noop
		if meta.OpenPort {
			closePort = s.openPort(srv, meta.Domain)
		}
		return func() {
			closePort()
			s.setTunnel(srv, TunnelStatus{})
		}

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

// buscar el router tarda unos segundos: se hace mientras el servidor arranca
func (s *Supervisor) openPort(srv *server, address string) (stop func()) {
	port, ok := properties.ReadPort(srv.dir)
	if !ok {
		port = properties.DefaultPort
	}
	closePort := func() {}
	done := make(chan struct{})
	go func() {
		defer close(done)
		shared, stop, err := s.tunnels.openPort(port, TCP)
		status := TunnelStatus{Provider: instance.DomainTunnel, Address: address, Router: RouterOpen}
		if err != nil {
			status.Router = RouterFailed
			s.setTunnel(srv, status)
			s.emit(srv.name, CodePortFailed, i18n.Params{"port": port, "error": err})
			return
		}
		closers := []func(){stop}
		closePort = func() {
			for _, stop := range closers {
				stop()
			}
		}
		code := CodePortOpened
		if shared {
			status.Router, code = RouterShared, CodePortShared
		}
		s.setTunnel(srv, status)
		s.emit(srv.name, code, i18n.Params{"port": port})
		if s.ExtraPorts == nil {
			return
		}
		for _, extra := range s.ExtraPorts(srv.dir) {
			label := extra.String()
			_, stop, err := s.tunnels.openPort(extra.Number, extra.Protocol)
			if err != nil {
				s.emit(srv.name, CodePortFailed, i18n.Params{"port": label, "error": err})
				continue
			}
			closers = append(closers, stop)
			status.Extra = append(slices.Clone(status.Extra), extra)
			s.setTunnel(srv, status)
			s.emit(srv.name, CodePortOpened, i18n.Params{"port": label})
		}
	}()
	return func() {
		<-done
		closePort()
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
