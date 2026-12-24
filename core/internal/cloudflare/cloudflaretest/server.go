// Package cloudflaretest imita la parte de la API de Cloudflare que usa el panel
package cloudflaretest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
)

const Token = "bueno"

type Server struct {
	Zone string

	mu      sync.Mutex
	records []map[string]any
	batches int
	next    int
	refuse  string
}

func (s *Server) Refuse(message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refuse = message
}

func (s *Server) Add(record map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.add(record)
}

func (s *Server) add(record map[string]any) {
	s.next++
	record["id"] = fmt.Sprint(s.next)
	s.records = append(s.records, record)
}

// List los devuelve como "tipo nombre destino comentario"
func (s *Server) List() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := []string{}
	for _, record := range s.records {
		value := fmt.Sprint(record["content"])
		if data, ok := record["data"].(map[string]any); ok {
			value = fmt.Sprintf("%v:%v", data["target"], data["port"])
		}
		list = append(list, strings.TrimSpace(fmt.Sprintf("%v %v %s %v", record["type"], record["name"], value, record["comment"])))
	}
	slices.Sort(list)
	return list
}

func (s *Server) Batches() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.batches
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fail := func(status, code int, message string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "errors": []any{map[string]any{"code": code, "message": message}}})
	}
	answer := func(result any) {
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": result})
	}
	if r.Header.Get("Authorization") != "Bearer "+Token {
		fail(http.StatusForbidden, 9109, "Invalid access token")
		return
	}
	_, path, _ := strings.Cut(r.URL.Path, "/zones")
	switch {
	case path == "":
		zones := []any{}
		if s.Zone != "" {
			zones = append(zones, map[string]any{"id": "z1", "name": s.Zone})
		}
		answer(zones)
	case path == "/z1/dns_records" && r.Method == http.MethodGet:
		found := []any{}
		for _, record := range s.records {
			if record["name"] == r.URL.Query().Get("name") {
				found = append(found, record)
			}
		}
		answer(found)
	case path == "/z1/dns_records/batch" && r.Method == http.MethodPost:
		if s.refuse != "" {
			fail(http.StatusBadRequest, 1004, s.refuse)
			return
		}
		var body struct{ Deletes, Puts, Posts []map[string]any }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			fail(http.StatusBadRequest, 1, err.Error())
			return
		}
		s.batches++
		for _, gone := range append(body.Deletes, body.Puts...) {
			s.records = slices.DeleteFunc(s.records, func(record map[string]any) bool { return record["id"] == gone["id"] })
		}
		s.records = append(s.records, body.Puts...)
		for _, record := range body.Posts {
			s.add(record)
		}
		answer(map[string]any{})
	default:
		fail(http.StatusNotFound, 7003, "not found")
	}
}
