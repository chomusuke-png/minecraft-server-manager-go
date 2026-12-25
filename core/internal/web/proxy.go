package web

import (
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"minecraft-manager/internal/logx"
)

const forwardedFor = "X-Forwarded-For"

func parseProxies(text string) ([]netip.Prefix, error) {
	var proxies []netip.Prefix
	for each := range strings.SplitSeq(text, ",") {
		if each = strings.TrimSpace(each); each == "" {
			continue
		}
		if address, err := netip.ParseAddr(each); err == nil {
			address = address.Unmap()
			proxies = append(proxies, netip.PrefixFrom(address, address.BitLen()))
			continue
		}
		network, err := netip.ParsePrefix(each)
		if err != nil {
			return nil, fmt.Errorf("--trusted-proxy: %q no es una IP ni una red como 10.0.0.0/8", each)
		}
		proxies = append(proxies, network.Masked())
	}
	return proxies, nil
}

func (a *auth) isProxy(address netip.Addr) bool {
	return slices.ContainsFunc(a.proxies, func(network netip.Prefix) bool { return network.Contains(address) })
}

// clientIP solo le cree al proxy que se haya indicado: X-Forwarded-For lo puede
// inventar cualquiera para saltarse el limite de intentos
func (a *auth) clientIP(r *http.Request) string {
	remote, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	peer := remote.Addr().Unmap()
	forwarded := r.Header.Values(forwardedFor)
	if !a.isProxy(peer) {
		if len(forwarded) > 0 && peer.IsLoopback() {
			a.proxyHint.Do(func() {
				logx.Warn("El panel está detrás de un proxy o túnel, y todos los que entran parecen el mismo.")
				logx.Detail("Cinco contraseñas malas de cualquiera bloquean la entrada a todos. Agrega --trusted-proxy %s para distinguirlos.", peer)
			})
		}
		return peer.String()
	}
	// cada proxy agrega al final a quien le hablo: lo de mas a la izquierda lo
	// pudo escribir el visitante
	for _, each := range slices.Backward(strings.Split(strings.Join(forwarded, ","), ",")) {
		address, err := netip.ParseAddr(strings.TrimSpace(each))
		if err != nil {
			break
		}
		if address = address.Unmap(); !a.isProxy(address) {
			return address.String()
		}
	}
	return peer.String()
}
