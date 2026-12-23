package instance

import (
	"bufio"
	"regexp"
	"strings"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/prompt"
)

// DomainTunnel es usar un dominio propio con el puerto abierto en el router, en
// lugar de un tunel
const DomainTunnel = "domain"

var domainName = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$`)

// CleanDomain deja un dominio como va en el DNS, o da error si no lo es
func CleanDomain(name string) (string, error) {
	cleaned := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".")
	if len(cleaned) > 253 || !domainName.MatchString(cleaned) {
		return "", i18n.NewError("settings.domain_invalid", i18n.Params{"domain": name})
	}
	return cleaned, nil
}

// PromptDomain pide el dominio en el menu de consola. Enter deja el actual, si hay
func PromptDomain(reader *bufio.Reader, current string) string {
	check := func(input string) (string, bool, string) {
		cleaned, err := CleanDomain(input)
		if err != nil {
			return "", false, i18n.Mark("Dominio inválido. Escríbelo completo, por ejemplo survival.midominio.com.")
		}
		return cleaned, true, ""
	}
	question := i18n.Translate("[?] Dominio del servidor (ej. survival.midominio.com)")
	if current != "" {
		return prompt.LoopDefault(reader, question+prompt.Default(prompt.OriginCurrent, current)+": ", current, check)
	}
	name, _ := prompt.Loop(reader, question+": ", check)
	return name
}
