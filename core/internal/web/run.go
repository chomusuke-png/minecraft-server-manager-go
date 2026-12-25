package web

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"minecraft-manager/internal/approot"
	"minecraft-manager/internal/config"
	"minecraft-manager/internal/logx"
	"minecraft-manager/internal/playit"
	"minecraft-manager/internal/relaunch"
	"minecraft-manager/internal/supervisor"
)

// lo que puede tardar en apagarse un servidor guardando el mundo, mas margen
const shutdownTimeout = 2 * time.Minute

func UsersPath() string {
	return approot.Path("panel_users.json")
}

func Run(cfg *config.Config, version string, args []string) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := flags.String("addr", "127.0.0.1:8080", "dirección y puerto donde escucha el panel")
	certFile := flags.String("tls-cert", "", "certificado TLS, para servir HTTPS")
	keyFile := flags.String("tls-key", "", "clave privada del certificado TLS")
	trusted := flags.String("trusted-proxy", "", "IP o red del proxy o túnel que está delante del panel, separadas por comas")
	if err := flags.Parse(args); err != nil {
		return err
	}
	proxies, err := parseProxies(*trusted)
	if err != nil {
		return err
	}
	useTLS := *certFile != "" || *keyFile != ""
	if useTLS && (*certFile == "" || *keyFile == "") {
		return errors.New("--tls-cert y --tls-key van juntos")
	}

	// el panel lo puede usar alguien en otra maquina: playit va sin ventana y
	// con su salida en playit.log, de donde sale el link de vinculacion
	playit.Headless = true

	store := config.NewStore(cfg, config.Path())
	sup := supervisor.New(store)
	panel, err := NewServer(store, version, sup, UsersPath())
	if err != nil {
		return fmt.Errorf("no se pudieron cargar las cuentas del panel: %w", err)
	}

	panel.auth.proxies = proxies
	sup.ExtraPorts = panel.ExtraPorts

	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}

	scheme := "http"
	if useTLS {
		scheme = "https"
	}
	logx.Success("Panel escuchando en %s://%s", scheme, listener.Addr())
	if !useTLS && !isLoopback(listener.Addr()) {
		logx.Warn("El panel es accesible desde la red sin HTTPS: la contraseña viaja sin cifrar.")
		logx.Detail("Usa --tls-cert y --tls-key, o ponlo detrás de un proxy o túnel con HTTPS.")
	}
	if token := panel.SetupToken(); token != "" {
		logx.Info("Todavía no hay administrador. Ábrelo en el navegador y usa este código para crearlo: %s", token)
	}

	if state, updated := relaunch.Opened(); updated {
		panel.resume(state)
	}
	tasks, stopTasks := context.WithCancel(context.Background())
	defer stopTasks()
	go panel.RunTasks(tasks)
	go panel.RunDNS(tasks)

	httpServer := &http.Server{
		Handler:           panel,
		ReadHeaderTimeout: 10 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		if useTLS {
			serveErr <- httpServer.ServeTLS(listener, *certFile, *keyFile)
		} else {
			serveErr <- httpServer.Serve(listener)
		}
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)

	restarting := false
	select {
	case <-panel.restart:
		restarting = true
	case <-relaunch.ParentGone():
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			sup.StopAll(shutdownTimeout)
			return err
		}
	case <-signals:
	}

	// una tarea no tiene que encender nada mientras se apaga todo
	stopTasks()
	logx.Info("\nCerrando el panel: deteniendo los servidores y guardando los mundos...")
	// primero los servidores: en Windows el Ctrl+C tambien les llega a ellos, y
	// si se cierran antes de pedirles el stop el supervisor lo toma como caida
	sup.StopAll(shutdownTimeout)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// los streams abiertos no terminan solos: se cortan al vencer el contexto
	_ = httpServer.Shutdown(ctx)
	if restarting {
		return relaunch.Err
	}
	logx.Success("Panel cerrado.")
	return nil
}

func isLoopback(addr net.Addr) bool {
	tcp, ok := addr.(*net.TCPAddr)
	return ok && tcp.IP.IsLoopback()
}
