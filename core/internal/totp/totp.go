// codigos de un solo uso como los de Google Authenticator (RFC 6238), con los
// valores que entienden todas las apps: SHA-1, 6 digitos y 30 segundos
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	period      = 30
	secretBytes = 20
	// los relojes del celular y del servidor no son exactamente iguales
	tolerance = 1
)

var encoding = base32.StdEncoding.WithPadding(base32.NoPadding)

func NewSecret() string {
	secret := make([]byte, secretBytes)
	// desde Go 1.24 no falla nunca: si no hay azar, cierra el programa
	_, _ = rand.Read(secret)
	return encoding.EncodeToString(secret)
}

func URL(issuer, account, secret string) string {
	query := url.Values{"secret": {secret}, "issuer": {issuer}}
	// varias apps muestran un "+" tal cual en vez de un espacio
	return "otpauth://totp/" + url.PathEscape(issuer+":"+account) + "?" + strings.ReplaceAll(query.Encode(), "+", "%20")
}

func Code(secret string, at time.Time) (string, error) {
	return codeAt(secret, at.Unix()/period)
}

func codeAt(secret string, step int64) (string, error) {
	key, err := encoding.DecodeString(secret)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha1.New, key)
	_ = binary.Write(mac, binary.BigEndian, step)
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:]) & 0x7fffffff
	return fmt.Sprintf("%06d", value%1_000_000), nil
}

// Check devuelve el periodo del codigo, para no aceptar el mismo dos veces: solo
// valen los posteriores a after
func Check(secret, code string, at time.Time, after int64) (step int64, ok bool) {
	now := at.Unix() / period
	for candidate := now - tolerance; candidate <= now+tolerance; candidate++ {
		expected, err := codeAt(secret, candidate)
		if err != nil {
			return 0, false
		}
		if candidate > after && subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 {
			return candidate, true
		}
	}
	return 0, false
}
