package app

import (
	"bufio"
	"os"
	"path/filepath"

	"minecraft-manager/internal/backup"
	"minecraft-manager/internal/config"
	"minecraft-manager/internal/downloader"
	"minecraft-manager/internal/eula"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/lock"
	"minecraft-manager/internal/logx"
	"minecraft-manager/internal/mods"
	"minecraft-manager/internal/properties"
	"minecraft-manager/internal/runner"
)

func Run(cfg *config.Config, version string) {
	reader := bufio.NewReader(os.Stdin)

	checkForUpdates(reader, cfg, version)

	for {
		selectedInstanceDir := runMenuLoop(reader, cfg, version)
		if selectedInstanceDir == "" {
			logx.Info("Operación cancelada.")
			return
		}

		logx.Info("\nTrabajando sobre instancia: %s", selectedInstanceDir)

		// mientras se prepara y corre, el panel web no puede usar esta instancia
		instanceLock, err := lock.Acquire(selectedInstanceDir, filepath.Base(selectedInstanceDir), lock.OwnerCLI)
		if err != nil {
			logx.Error("%v", err)
			continue
		}

		dl := downloader.New(selectedInstanceDir, cfg.JavaPath)

		if !ensureServerJar(reader, selectedInstanceDir, cfg, dl) {
			instanceLock.Release()
			logx.Error("No se puede iniciar sin un archivo de servidor.")
			continue
		}

		mcVersion := ""
		if meta, err := instance.LoadMeta(selectedInstanceDir); err == nil {
			mcVersion = meta.MCVersion
		}

		if err := properties.SetupInitialProperties(reader, selectedInstanceDir, mcVersion); err != nil {
			instanceLock.Release()
			logx.Error("Error configurando propiedades: %v", err)
			return
		}

		stopTunnel := setupTunnel(reader, cfg, dl, selectedInstanceDir)

		if err := eula.EnsureEulaAccepted(reader, selectedInstanceDir); err != nil {
			logx.Error("Error con el EULA: %v", err)
			stopTunnel()
			instanceLock.Release()
			continue
		}

		mods.DisableClientMods(selectedInstanceDir)

		logx.Info("\nEjecutando tareas de mantenimiento...")
		instanceName := filepath.Base(selectedInstanceDir)
		keepMin := cfg.BackupKeepMin
		if meta, err := instance.LoadMeta(selectedInstanceDir); err == nil && meta.BackupKeepMin > 0 {
			keepMin = meta.BackupKeepMin
		}
		bm := backup.New(selectedInstanceDir, instanceName, cfg.BackupRetentionDays, keepMin)
		if err := bm.CreateBackup(); err != nil {
			logx.Error("Alerta de backup: %v", err)
		}

		svr := runner.New(cfg)
		svr.Start(selectedInstanceDir)
		stopTunnel()
		instanceLock.Release()
		return
	}
}
