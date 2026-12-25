package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/instance"
	"minecraft-manager/internal/supervisor"
	"minecraft-manager/internal/world"
)

const rulesTimeout = 30 * time.Second

type rulesView struct {
	Running bool         `json:"running"`
	Rules   []world.Rule `json:"rules"`
}

func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	summary, err := s.notBusy(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	view, err := s.readRules(summary)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// los comandos que las consultan responden de a una y en el idioma del servidor:
// se le pide que guarde y se leen todas del mundo
func (s *Server) readRules(summary instance.Summary) (rulesView, error) {
	view := rulesView{Running: s.servers.Status(summary.Name).State == supervisor.StateRunning}
	if view.Running {
		switch s.saveWorld(summary.Name, "save-all", min(rulesTimeout, s.saveTimeout)) {
		case saveNoAnswer:
			return view, i18n.NewError(codeRulesNoAnswer, nil)
		case saveServerChanged:
			view.Running = false
		}
	}
	var err error
	view.Rules, err = world.Rules(summary.Dir, dimensionsApart(summary))
	return view, err
}

func (s *Server) handleChangeRules(w http.ResponseWriter, r *http.Request) {
	var body map[string]json.RawMessage
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	summary, err := s.notBusy(r.PathValue("name"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	if s.servers.Status(summary.Name).State != supervisor.StateRunning {
		writeError(w, r, i18n.NewError(supervisor.CodeNotRunning, i18n.Params{"name": summary.Name}))
		return
	}
	apart := dimensionsApart(summary)
	current, err := world.Rules(summary.Dir, apart)
	if err != nil {
		writeError(w, r, err)
		return
	}
	wanted, err := parseRules(body, current)
	if err != nil {
		writeError(w, r, err)
		return
	}
	for _, rule := range wanted {
		for _, command := range ruleCommands(rule, apart) {
			if err := s.servers.Send(summary.Name, command); err != nil {
				writeError(w, r, err)
				return
			}
		}
	}

	view, err := s.readRules(summary)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var refused []string
	for _, rule := range wanted {
		if !slices.ContainsFunc(view.Rules, func(now world.Rule) bool { return now.Name == rule.Name && now.Value == rule.Value }) {
			refused = append(refused, strings.TrimPrefix(rule.Name, "minecraft:"))
		}
	}
	if len(refused) > 0 {
		writeError(w, r, i18n.NewError(codeRulesNotApplied, i18n.Params{"names": strings.Join(refused, ", ")}))
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// solo las que tiene el mundo: el nombre va adentro de un comando
func parseRules(body map[string]json.RawMessage, current []world.Rule) ([]world.Rule, error) {
	wanted := []world.Rule{}
	for _, rule := range current {
		raw, ok := body[rule.Name]
		if !ok {
			continue
		}
		delete(body, rule.Name)
		var err error
		switch rule.Value.(type) {
		case bool:
			var value bool
			err = json.Unmarshal(raw, &value)
			rule.Value = value
		default:
			var value int64
			err = json.Unmarshal(raw, &value)
			rule.Value = value
		}
		if err != nil || string(raw) == "null" {
			return nil, i18n.NewError(codeRulesInvalid, i18n.Params{"name": rule.Name})
		}
		wanted = append(wanted, rule)
	}
	for name := range body {
		return nil, i18n.NewError(codeRulesInvalid, i18n.Params{"name": name})
	}
	return wanted, nil
}

func ruleCommands(rule world.Rule, apart bool) []string {
	command := "gamerule " + rule.Name + " " + fmt.Sprint(rule.Value)
	if !apart {
		return []string{command}
	}
	return []string{
		command,
		"execute in minecraft:the_nether run " + command,
		"execute in minecraft:the_end run " + command,
	}
}
