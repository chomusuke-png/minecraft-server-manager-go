package web

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"os"

	"minecraft-manager/internal/downloader"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/integration"
	"minecraft-manager/internal/lock"
	"minecraft-manager/internal/logx"
	"minecraft-manager/internal/properties"
	"minecraft-manager/internal/world"
)

const maxWorldUpload = 8 << 30

type worldView struct {
	world.World
	// lo abrio una version de Minecraft mas nueva que la del servidor
	Newer bool `json:"newer"`
}

// solo Paper guarda el nether y el end en carpetas aparte
func dimensionsApart(summary instance.Summary) bool {
	return summary.Meta != nil && summary.Meta.LoaderType == "paper"
}

func (s *Server) handleListWorlds(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	s.respondWorlds(w, r, summary)
}

func (s *Server) respondWorlds(w http.ResponseWriter, r *http.Request, summary instance.Summary) {
	worlds, err := world.List(summary.Dir)
	if err != nil {
		writeError(w, r, err)
		return
	}
	views := make([]worldView, len(worlds))
	for i, each := range worlds {
		each.Seed = ""
		views[i] = worldView{World: each, Newer: summary.Meta != nil && newerWorld(each.Version, summary.Meta.MCVersion)}
	}
	writeJSON(w, http.StatusOK, views)
}

func newerWorld(version, server string) bool {
	return downloader.IsMCRelease(version) && downloader.IsMCRelease(server) && downloader.CompareMCVersions(version, server) > 0
}

// changeWorlds toma la instancia, que tiene que estar detenida, y responde la
// lista como quedo
func (s *Server) changeWorlds(w http.ResponseWriter, r *http.Request, change func(instance.Summary) error) {
	name := r.PathValue("name")
	if isActive(s.servers.Status(name).State) {
		writeError(w, r, i18n.NewError(codeWorldStopFirst, nil))
		return
	}
	summary, err := s.idle(name)
	if err != nil {
		writeError(w, r, err)
		return
	}
	held, err := lock.Acquire(summary.Dir, summary.Name, lock.OwnerPanel)
	if err != nil {
		writeError(w, r, err)
		return
	}
	err = change(summary)
	held.Release()
	s.sizes.forget(summary.Name)
	if err != nil {
		writeError(w, r, err)
		return
	}
	s.respondWorlds(w, r, summary)
}

// tambien a las desactivadas: el plugin sigue ahi y se pueden volver a activar. el
// cambio ya esta hecho, asi que si una falla solo se avisa
func (s *Server) tellIntegrations(summary instance.Summary, tell func(integration.Worlds) error) {
	for _, item := range s.integrations {
		if found, ok := item.(integration.Worlds); ok {
			if err := tell(found); err != nil {
				logx.Warn("No se pudieron actualizar los datos de %s en %s: %v", item.ID(), summary.Name, err)
			}
		}
	}
}

func (s *Server) handleCreateWorld(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name      string `json:"name"`
		Seed      string `json:"seed"`
		WorldType string `json:"worldType"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	s.changeWorlds(w, r, func(summary instance.Summary) error {
		before := world.Active(summary.Dir)
		version := ""
		if summary.Meta != nil {
			version = summary.Meta.MCVersion
		}
		levelType, err := properties.LevelType(body.WorldType, version)
		if err != nil {
			return err
		}
		if err := world.Create(summary.Dir, body.Name, body.Seed, levelType); err != nil {
			return err
		}
		s.tellIntegrations(summary, func(item integration.Worlds) error { return item.WorldUsed(summary.Dir, before, body.Name) })
		return nil
	})
}

func (s *Server) handleUseWorld(w http.ResponseWriter, r *http.Request) {
	s.changeWorlds(w, r, func(summary instance.Summary) error {
		before, name := world.Active(summary.Dir), r.PathValue("world")
		if err := world.Use(summary.Dir, name); err != nil {
			return err
		}
		s.tellIntegrations(summary, func(item integration.Worlds) error { return item.WorldUsed(summary.Dir, before, name) })
		return nil
	})
}

func (s *Server) handleRenameWorld(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	s.changeWorlds(w, r, func(summary instance.Summary) error {
		name := r.PathValue("world")
		if err := world.Rename(summary.Dir, name, body.Name); err != nil {
			return err
		}
		s.tellIntegrations(summary, func(item integration.Worlds) error { return item.WorldRenamed(summary.Dir, name, body.Name) })
		return nil
	})
}

func (s *Server) handleDeleteWorld(w http.ResponseWriter, r *http.Request) {
	s.changeWorlds(w, r, func(summary instance.Summary) error {
		name := r.PathValue("world")
		active := world.IsActive(summary.Dir, name)
		if err := world.Delete(summary.Dir, name); err != nil {
			return err
		}
		s.tellIntegrations(summary, func(item integration.Worlds) error { return item.WorldDeleted(summary.Dir, name, active) })
		return nil
	})
}

// se puede con el servidor andando: queda guardado al lado del que esta en uso
func (s *Server) handleUploadWorld(w http.ResponseWriter, r *http.Request) {
	summary, err := s.notBusy(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	uploaded, filename, err := receiveWorld(w, r, summary.Dir)
	if err != nil {
		writeError(w, r, err)
		return
	}
	job, err := s.jobs.start(summary.Name, "world", languageOf(r), func(report func(JobProgress)) error {
		defer s.sizes.forget(summary.Name)
		defer os.Remove(uploaded)
		return world.Import(summary.Dir, uploaded, world.ImportOptions{
			Filename: filename, Apart: dimensionsApart(summary), Progress: backupProgress(report),
		})
	})
	if err != nil {
		_ = os.Remove(uploaded)
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func receiveWorld(w http.ResponseWriter, r *http.Request, dir string) (path, filename string, err error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxWorldUpload)
	reader, err := r.MultipartReader()
	if err != nil {
		return "", "", i18n.Wrap(err, codeBadRequest, i18n.Params{"error": err.Error()})
	}
	part, err := reader.NextPart()
	if err != nil || part.FormName() != "file" {
		return "", "", i18n.NewError(codeBadRequest, i18n.Params{"error": "file"})
	}
	file, err := world.NewUpload(dir)
	if err != nil {
		return "", "", err
	}
	_, err = io.Copy(file, part)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(file.Name())
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			err = i18n.NewError(codeUploadTooLarge, i18n.Params{"maxGB": maxWorldUpload >> 30})
		}
		return "", "", err
	}
	return file.Name(), part.FileName(), nil
}

func (s *Server) handleDownloadWorld(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("world")
	summary, err := s.notBusy(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	active := world.IsActive(summary.Dir, name)
	// copiado mientras el servidor lo escribe puede salir danado
	check := func() error {
		if active && isActive(s.servers.Status(summary.Name).State) {
			return i18n.NewError(codeWorldStopFirst, nil)
		}
		return nil
	}
	if err := check(); err != nil {
		writeError(w, r, err)
		return
	}
	started := false
	err = world.Export(summary.Dir, name, dimensionsApart(summary), func() io.Writer {
		started = true
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": summary.Name + "-" + name + ".zip"}))
		w.Header().Set("Content-Type", "application/zip")
		return w
	}, check)
	switch {
	case err != nil && started:
		// ya se mando una parte: se corta para que el navegador la de por fallida
		panic(http.ErrAbortHandler)
	case err != nil:
		writeError(w, r, err)
	}
}
