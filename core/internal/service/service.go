// el paquete service tiene las operaciones sobre instancias sin ninguna
// pregunta de por medio: reciben todo lo que necesitan ya decidido. el CLI las
// usa despues de preguntar, y el panel web despues de leer el pedido
package service

import (
	"minecraft-manager/internal/i18n"
	"strings"

	"minecraft-manager/internal/downloader"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/java"
	"minecraft-manager/internal/properties"
)

// InstallRequest es lo que se pide instalar. lo que quede vacio se completa
// igual que lo haria Enter en el CLI
type InstallRequest struct {
	LoaderType string
	// vacio = la release mas reciente que soporte el loader
	MCVersion string
	// vacio = la estable, o la mas reciente si no hay estable
	LoaderVersion string
	// solo para Arclight y solo si LoaderVersion va vacio. vacio = la primera
	// base disponible
	ArclightBase string
	// vacio = el de la instancia o el global si cumplen, si no uno de runtimes/
	// o uno descargado de Adoptium
	JavaPath string
}

// Plan es una instalacion ya resuelta y validada, lista para aplicar
type Plan struct {
	LoaderType    string
	MCVersion     string
	LoaderVersion string
	// vacio = resolverlo sin preguntar al aplicar
	JavaPath string
	// el Java que pide Mojang para la version. con JavaPath vacio, 0 significa
	// consultarlo al aplicar. con JavaPath puesto se guarda tal cual, porque
	// quien eligio el java ya lo consulto
	JavaMajor int
}

// las consultas a internet y la instalacion van por variables para que los
// tests no dependan de las APIs de cada loader
var (
	mcVersionsFor       = downloader.MCVersionsFor
	loaderVersionsFor   = downloader.LoaderVersionsFor
	arclightBasesFor    = downloader.ArclightBasesFor
	arclightVersionsFor = downloader.ArclightVersionsFor
	javaMajorFor        = downloader.JavaMajorForVersion
	resolveJava         = java.ResolveAuto
	install             = func(dir, javaPath, loaderType, mcVersion, loaderVersion string) (string, []string, error) {
		return downloader.New(dir, javaPath).Install(loaderType, mcVersion, loaderVersion)
	}
)

// ResolveInstall completa y valida un pedido contra lo que publica cada
// loader. si la API del loader no responde, la version de Minecraft se acepta
// sin validar, igual que en el CLI
func ResolveInstall(req InstallRequest) (Plan, error) {
	label, ok := downloader.LoaderLabel(req.LoaderType)
	if !ok {
		return Plan{}, i18n.NewError("loader.unknown", i18n.Params{"loader": req.LoaderType})
	}

	mcVersion, err := resolveMCVersion(label, req.LoaderType, req.MCVersion)
	if err != nil {
		return Plan{}, err
	}

	loaderVersion, err := resolveLoaderVersion(label, req, mcVersion)
	if err != nil {
		return Plan{}, err
	}

	return Plan{
		LoaderType:    req.LoaderType,
		MCVersion:     mcVersion,
		LoaderVersion: loaderVersion,
		JavaPath:      req.JavaPath,
	}, nil
}

func resolveMCVersion(label, loaderType, requested string) (string, error) {
	available, err := mcVersionsFor(loaderType)
	if err != nil {
		if requested == "" {
			return "", i18n.Wrap(err, "mc_version.unavailable", i18n.Params{"loader": label, "error": err})
		}
		return requested, nil
	}

	if requested == "" {
		if newest := available.Newest(); newest != "" {
			return newest, nil
		}
		return "", i18n.NewError("mc_version.none_published", i18n.Params{"loader": label})
	}

	if !available.Supports(requested) {
		return "", i18n.NewError("mc_version.unsupported", i18n.Params{
			"loader": label, "version": requested, "closest": available.Closest(requested, 3),
		})
	}
	return requested, nil
}

func resolveLoaderVersion(label string, req InstallRequest, mcVersion string) (string, error) {
	var available downloader.LoaderVersionList
	var err error

	switch req.LoaderType {
	case "vanilla":
		return "", nil
	case "arclight":
		base, baseErr := arclightBase(req, mcVersion)
		if baseErr != nil {
			return "", baseErr
		}
		available, err = arclightVersionsFor(mcVersion, base)
	default:
		available, err = loaderVersionsFor(req.LoaderType, mcVersion)
	}
	if err != nil {
		return "", err
	}

	if req.LoaderVersion == "" {
		if version := available.Default(); version != "" {
			return version, nil
		}
		return "", i18n.NewError("loader_version.none", i18n.Params{"loader": label, "mcVersion": mcVersion})
	}
	if !available.Accepts(req.LoaderVersion) {
		return "", i18n.NewError("loader_version.unsupported", i18n.Params{"loader": label, "version": req.LoaderVersion, "mcVersion": mcVersion})
	}
	return req.LoaderVersion, nil
}

// arclightBase sale de la version pedida (que ya trae la base adelante), de la
// base pedida o, si no hay ninguna, de la primera que publique Arclight
func arclightBase(req InstallRequest, mcVersion string) (string, error) {
	base := req.ArclightBase
	if req.LoaderVersion != "" {
		prefix, _, found := strings.Cut(req.LoaderVersion, "-")
		if !found {
			return "", i18n.NewError("arclight.version_invalid", i18n.Params{"version": req.LoaderVersion})
		}
		base = prefix
	}

	bases, err := arclightBasesFor(mcVersion)
	if err != nil {
		return "", err
	}
	if base == "" {
		return bases[0], nil
	}
	for _, available := range bases {
		if available == base {
			return base, nil
		}
	}
	return "", i18n.NewError("arclight.base_unavailable", i18n.Params{"base": base, "mcVersion": mcVersion})
}

// ApplyInstall descarga e instala el plan en la instancia y lo guarda en su
// instance.json, sin tocar la RAM ni el tunel.
// globalJava es el java_path de config.json, para cuando la instancia no
// tiene uno propio
func ApplyInstall(dir string, plan Plan, globalJava string) (*instance.InstanceMeta, error) {
	meta, err := instance.LoadMeta(dir)
	if err != nil {
		meta = &instance.InstanceMeta{}
	}

	javaMajor := plan.JavaMajor
	if javaMajor == 0 && plan.JavaPath == "" {
		javaMajor = javaMajorFor(plan.MCVersion)
	}
	// si Mojang no responde pero la version no cambio, sigue valiendo lo que se
	// guardo al instalar
	if javaMajor == 0 && plan.MCVersion == meta.MCVersion {
		javaMajor = meta.JavaMajor
	}

	javaPath := plan.JavaPath
	if javaPath == "" {
		candidate := meta.JavaPath
		if candidate == "" {
			candidate = globalJava
		}
		requirement := java.RequireFor(plan.LoaderType, plan.MCVersion).WithMojangMinimum(javaMajor)
		javaPath, err = resolveJava(requirement, candidate)
		if err != nil {
			return nil, err
		}
	}

	loaderVersion, launchArgs, err := install(dir, javaPath, plan.LoaderType, plan.MCVersion, plan.LoaderVersion)
	if err != nil {
		return nil, i18n.Wrap(err, "install.failed", i18n.Params{"loader": plan.LoaderType, "mcVersion": plan.MCVersion, "error": err})
	}

	meta.ApplyInstall(instance.Installed{
		LoaderType:    plan.LoaderType,
		MCVersion:     plan.MCVersion,
		LoaderVersion: loaderVersion,
		LaunchArgs:    launchArgs,
		JavaPath:      javaPath,
		JavaMajor:     javaMajor,
	})
	if err := instance.SaveMeta(dir, *meta); err != nil {
		return nil, i18n.Wrap(err, "install.meta_not_saved", i18n.Params{"error": err})
	}
	return meta, nil
}

// InstallServer es ResolveInstall seguido de ApplyInstall
func InstallServer(dir string, req InstallRequest, globalJava string) (*instance.InstanceMeta, error) {
	plan, err := ResolveInstall(req)
	if err != nil {
		return nil, err
	}
	return ApplyInstall(dir, plan, globalJava)
}

// Settings son los ajustes de una instancia que no requieren reinstalar.
// los campos nil quedan como estaban
type Settings struct {
	// 0 = usar el global de config.json
	RAMGB          *int
	TunnelProvider *string
	// hace falta para usar instance.DomainTunnel. vacio lo borra
	Domain *string
	// solo se aplica si la instancia ya tiene server.properties
	Port *int
}

// UpdateSettings valida y guarda los ajustes. no aplica nada si alguno es
// invalido, para no dejar la instancia a medio cambiar
func UpdateSettings(dir string, settings Settings) (*instance.InstanceMeta, error) {
	if settings.RAMGB != nil && *settings.RAMGB < 0 {
		return nil, i18n.NewError("settings.ram_invalid", nil)
	}
	if settings.TunnelProvider != nil && !instance.ValidTunnel(*settings.TunnelProvider) {
		return nil, i18n.NewError("settings.tunnel_unknown", i18n.Params{"tunnel": *settings.TunnelProvider})
	}
	if settings.Port != nil && (*settings.Port <= 0 || *settings.Port > 65535) {
		return nil, i18n.NewError("properties.port_invalid", i18n.Params{"port": *settings.Port})
	}

	meta, err := instance.LoadMeta(dir)
	if err != nil {
		meta = &instance.InstanceMeta{}
	}
	if settings.RAMGB != nil {
		meta.RAMGB = *settings.RAMGB
	}
	if settings.TunnelProvider != nil {
		meta.TunnelProvider = *settings.TunnelProvider
	}
	if settings.Domain != nil {
		meta.Domain = *settings.Domain
		if meta.Domain != "" {
			if meta.Domain, err = instance.CleanDomain(meta.Domain); err != nil {
				return nil, err
			}
		}
	}
	if meta.TunnelProvider == instance.DomainTunnel && meta.Domain == "" {
		return nil, i18n.NewError("settings.domain_missing", nil)
	}
	if err := instance.SaveMeta(dir, *meta); err != nil {
		return nil, i18n.Wrap(err, "instance.meta_save_failed", i18n.Params{"error": err})
	}

	if settings.Port != nil {
		if _, err := properties.SetPort(dir, *settings.Port); err != nil {
			return nil, err
		}
	}
	return meta, nil
}
