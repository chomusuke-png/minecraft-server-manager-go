package web

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"time"

	"minecraft-manager/internal/files"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
)

// la ruta del archivo va en ?path=, relativa a la carpeta de la instancia

func (s *Server) handleListFiles(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	entries, err := files.List(summary.Dir, r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, entries)
}

func (s *Server) handleReadFile(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	text, err := files.ReadText(summary.Dir, r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, text)
}

// handleWriteFile guarda un archivo de texto. se puede con el servidor andando:
// casi todo se lee recien al arrancar
func (s *Server) handleWriteFile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Content  string    `json:"content"`
		Modified time.Time `json:"modified"`
	}
	// escapado en JSON el texto puede ocupar hasta seis veces mas
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 6*files.MaxTextBytes+maxBodyBytes))
	if err := decoder.Decode(&body); err != nil {
		writeError(w, r, i18n.Wrap(err, codeBadRequest, i18n.Params{"error": err.Error()}))
		return
	}
	summary, err := s.notBusy(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	text, err := files.WriteText(summary.Dir, r.URL.Query().Get("path"), body.Content, body.Modified)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, text)
}

func (s *Server) handleDownloadFile(w http.ResponseWriter, r *http.Request) {
	summary, err := instance.Get(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	name := r.URL.Query().Get("path")
	file, info, err := files.Open(summary.Dir, name)
	if err != nil {
		writeError(w, r, err)
		return
	}
	defer file.Close()
	// siempre como descarga: un .html de la instancia no puede correr en el panel
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(name)}))
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, "", info.ModTime(), file)
}

// handleUploadFile recibe archivos para la carpeta de ?path=. con ?overwrite=1
// reemplaza los que ya existan
func (s *Server) handleUploadFile(w http.ResponseWriter, r *http.Request) {
	summary, err := s.notBusy(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	query := r.URL.Query()

	r.Body = http.MaxBytesReader(w, r.Body, files.MaxUploadBytes)
	reader, err := r.MultipartReader()
	if err != nil {
		writeError(w, r, i18n.Wrap(err, codeBadRequest, i18n.Params{"error": err.Error()}))
		return
	}
	saved := 0
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err == nil && part.FormName() != "file" {
			continue
		}
		if err == nil {
			err = files.Save(summary.Dir, query.Get("path"), part.FileName(), part, query.Get("overwrite") == "1")
		}
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				err = i18n.NewError(codeUploadTooLarge, i18n.Params{"maxGB": files.MaxUploadBytes >> 30})
			}
			writeError(w, r, err)
			return
		}
		saved++
		s.sizes.forget(summary.Name)
	}
	if saved == 0 {
		writeError(w, r, i18n.NewError(codeBadRequest, i18n.Params{"error": "file"}))
		return
	}
	s.handleListFiles(w, r)
}

// handleDeleteFile pide el servidor detenido: borrarle el mundo o un .jar
// mientras los usa lo rompe, y en Windows ademas falla a la mitad
func (s *Server) handleDeleteFile(w http.ResponseWriter, r *http.Request) {
	summary, err := s.idle(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := files.Remove(summary.Dir, r.URL.Query().Get("path")); err != nil {
		writeError(w, r, err)
		return
	}
	s.sizes.forget(summary.Name)
	w.WriteHeader(http.StatusNoContent)
}

// notBusy devuelve la instancia si no tiene una tarea en curso, como una
// instalacion que este escribiendo sus archivos
func (s *Server) notBusy(name string) (instance.Summary, error) {
	summary, err := instance.Get(name)
	if err == nil && s.jobs.busy(summary.Name) {
		err = i18n.NewError(codeInstanceBusy, i18n.Params{"name": summary.Name})
	}
	return summary, err
}
