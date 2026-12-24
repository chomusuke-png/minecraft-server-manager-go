package instance

import (
	"bufio"
	"regexp"
	"strconv"
	"strings"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/prompt"
)

const DomainTunnel = "domain"

var domainName = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$`)

func CleanDomain(name string) (string, error) {
	cleaned := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".")
	if len(cleaned) > 253 || !domainName.MatchString(cleaned) {
		return "", i18n.NewError("settings.domain_invalid", i18n.Params{"domain": name})
	}
	return cleaned, nil
}

// CleanTunnelAddress deja el nombre, con su puerto si lo trae
func CleanTunnelAddress(address string) (string, error) {
	invalid := i18n.NewError("settings.tunnel_address_invalid", i18n.Params{"address": address})
	cleaned := strings.ToLower(strings.TrimSpace(address))
	if _, rest, found := strings.Cut(cleaned, "://"); found {
		cleaned = rest
	}
	host, port, hasPort := strings.Cut(strings.TrimSuffix(cleaned, "/"), ":")
	// un SRV no puede apuntar a una IP
	host, err := CleanDomain(host)
	if err != nil {
		return "", invalid
	}
	if !hasPort {
		return host, nil
	}
	number, err := strconv.Atoi(port)
	if err != nil || number <= 0 || number > 65535 {
		return "", invalid
	}
	return host + ":" + strconv.Itoa(number), nil
}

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
