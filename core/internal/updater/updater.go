package updater

import (
	"bufio"
	"errors"
	"fmt"
	"minecraft-manager/internal/downloader"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/java"
	"minecraft-manager/internal/logx"
	"minecraft-manager/internal/prompt"
	"minecraft-manager/internal/properties"
	"minecraft-manager/internal/service"
)

func UpdateLoader(instanceDir string, reader *bufio.Reader, javaPath string) error {
	meta, err := instance.LoadMeta(instanceDir)
	if err != nil {
		return i18n.Errorf(
			"instancia sin metadata: %w\nTip: las instancias creadas antes de esta versión no tienen instance.json.\nPuedes crearlo manualmente con el formato: {\"loader_type\": \"paper\", \"mc_version\": \"1.20.1\", \"ram_gb\": 4}",
			err,
		)
	}

	if meta.LoaderType == "" || meta.MCVersion == "" {
		return i18n.Errorf(
			"metadata incompleta: loader_type='%s', mc_version='%s'\n"+
				"La instancia puede haberse creado sin completar la descarga del JAR.\n"+
				"Edita instance.json manualmente o elimina la instancia y vuelve a crearla.",
			meta.LoaderType, meta.MCVersion,
		)
	}

	ramDisplay := "global (config.json)"
	if meta.RAMGB > 0 {
		ramDisplay = fmt.Sprintf("%dGB", meta.RAMGB)
	}
	logx.Info("\nInstancia actual: %s %s | RAM: %s", meta.LoaderType, meta.MCVersion, ramDisplay)

	// el loader va primero para que la version se elija entre las que soporta
	newLoaderType := promptLoaderType(reader, meta.LoaderType)

	newVersion, err := downloader.ChooseMCVersion(reader, newLoaderType, meta.MCVersion)
	if err != nil {
		if errors.Is(err, downloader.ErrCancelled) {
			logx.Info("Actualización cancelada.")
			return nil
		}
		return err
	}

	// la version que ya tiene solo sigue siendo valida si no cambio ni el loader
	// ni la version de Minecraft
	currentLoaderVersion := ""
	if newLoaderType == meta.LoaderType && newVersion == meta.MCVersion {
		currentLoaderVersion = meta.LoaderVersion
	}

	chosenLoaderVersion, err := downloader.ChooseLoaderVersion(reader, newLoaderType, newVersion, currentLoaderVersion)
	if err != nil {
		if errors.Is(err, downloader.ErrCancelled) {
			logx.Info("Actualización cancelada.")
			return nil
		}
		return err
	}

	updatedRAMGB := instance.PromptRAMUpdate(reader, meta.RAMGB)
	updatedTunnelProvider := instance.PromptTunnelProviderUpdate(reader, meta.TunnelProvider)
	updatedDomain := meta.Domain
	if updatedTunnelProvider == instance.DomainTunnel {
		updatedDomain = instance.PromptDomain(reader, meta.Domain)
	}

	// si Mojang no responde pero la version no cambio, sigue valiendo lo que se
	// guardo al instalar
	javaMajor := downloader.JavaMajorForVersion(newVersion)
	if javaMajor == 0 && newVersion == meta.MCVersion {
		javaMajor = meta.JavaMajor
	}

	requirement := java.RequireFor(newLoaderType, newVersion).WithMojangMinimum(javaMajor)
	resolvedJava, err := java.Resolve(reader, requirement, preferredJava(meta, javaPath))
	if err != nil {
		return err
	}

	logx.Info("Descargando %s %s...", newLoaderType, newVersion)
	plan := service.Plan{
		LoaderType:    newLoaderType,
		MCVersion:     newVersion,
		LoaderVersion: chosenLoaderVersion,
		JavaPath:      resolvedJava,
		JavaMajor:     javaMajor,
	}
	if _, err := service.ApplyInstall(instanceDir, plan, javaPath); err != nil {
		return err
	}

	settings := service.Settings{
		RAMGB:          &updatedRAMGB,
		TunnelProvider: &updatedTunnelProvider,
		Domain:         &updatedDomain,
	}
	if _, err := service.UpdateSettings(instanceDir, settings); err != nil {
		logx.Warn("Advertencia: no se pudo actualizar instance.json: %v", err)
	}

	if err := properties.UpdatePort(reader, instanceDir); err != nil {
		logx.Warn("Advertencia: no se pudo actualizar el puerto: %v", err)
	}

	logx.Success("Loader actualizado a %s %s exitosamente.", newLoaderType, newVersion)
	return nil
}

func preferredJava(meta *instance.InstanceMeta, globalJavaPath string) string {
	if meta.JavaPath != "" {
		return meta.JavaPath
	}
	return globalJavaPath
}

func promptLoaderType(reader *bufio.Reader, current string) string {
	i18n.Printf("\n[?] Tipo de loader:\n")
	downloader.PrintLoaderOptions("  ", current)

	parse := func(input string) (string, bool, string) {
		if loader, ok := downloader.LoaderByChoice(input); ok {
			return loader, true, ""
		}
		return "", false, "Entrada incorrecta, reintente."
	}

	if _, ok := downloader.LoaderChoice(current); ok {
		promptText := "\n" + prompt.MenuQuestion(len(downloader.Loaders), prompt.EnterKeepsCurrent)
		return prompt.LoopDefault(reader, promptText, current, parse)
	}

	// un loader que ya no existe no puede ser el default
	promptText := "\n" + prompt.MenuQuestion(len(downloader.Loaders), "")
	loader, _ := prompt.Loop(reader, promptText, parse)
	return loader
}
