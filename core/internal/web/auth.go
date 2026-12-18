package web

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"regexp"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"minecraft-manager/internal/i18n"
)

const (
	sessionCookie       = "msm_session"
	sessionTTL          = 12 * time.Hour
	rememberTTL         = 30 * 24 * time.Hour
	minPasswordLength   = 8
	maxLoginFailures    = 5
	loginFailuresWindow = 15 * time.Minute
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,32}$`)

// dummyHash es un hash valido de una contraseña al azar, para comparar contra
// algo con el mismo costo cuando no hay administrador
var dummyHash = sync.OnceValue(func() []byte {
	hash, err := bcrypt.GenerateFromPassword([]byte(randomToken(16)), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	return hash
})

// credentials es lo que se guarda en disco: nunca la contraseña, solo su hash
type credentials struct {
	Username     string `json:"username"`
	PasswordHash string `json:"password_hash"`
}

type session struct {
	username string
	expires  time.Time
}

// auth maneja la cuenta de administrador, las sesiones y el limite de intentos
type auth struct {
	path string

	mu       sync.Mutex
	admin    *credentials
	sessions map[string]session // por hash del token, nunca el token
	failures map[string][]time.Time
	// codigo de un solo uso que se imprime en la consola al arrancar sin
	// administrador: quien no ve la consola no puede reclamar el panel
	setupToken string

	now func() time.Time
}

func newAuth(path string) (*auth, error) {
	a := &auth{
		path:     path,
		sessions: map[string]session{},
		failures: map[string][]time.Time{},
		now:      time.Now,
	}

	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		var stored credentials
		if err := json.Unmarshal(data, &stored); err != nil {
			return nil, err
		}
		if stored.Username != "" && stored.PasswordHash != "" {
			a.admin = &stored
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}

	if a.admin == nil {
		a.setupToken = randomToken(6)
	}
	return a, nil
}

func randomToken(bytes int) string {
	buffer := make([]byte, bytes)
	if _, err := rand.Read(buffer); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buffer)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// needsSetup dice si todavia no hay administrador
func (a *auth) needsSetup() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.admin == nil
}

// SetupToken es el codigo a mostrar en la consola, vacio si ya hay administrador
func (a *auth) SetupToken() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.setupToken
}

// setup crea el administrador. solo funciona una vez y con el codigo de la consola
func (a *auth) setup(token, username, password string) error {
	if !usernamePattern.MatchString(username) {
		return i18n.NewError(codeUsernameInvalid, nil)
	}
	if len(password) < minPasswordLength {
		return i18n.NewError(codePasswordWeak, i18n.Params{"min": minPasswordLength})
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.admin != nil {
		return i18n.NewError(codeSetupDone, nil)
	}
	if subtle.ConstantTimeCompare([]byte(token), []byte(a.setupToken)) != 1 {
		return i18n.NewError(codeSetupTokenInvalid, nil)
	}

	admin := &credentials{Username: username, PasswordHash: string(hash)}
	data, err := json.MarshalIndent(admin, "", "    ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(a.path, data, 0600); err != nil {
		return err
	}
	a.admin = admin
	a.setupToken = ""
	return nil
}

// login revisa las credenciales y devuelve el token de una sesion nueva
func (a *auth) login(ip, username, password string, remember bool) (string, time.Duration, error) {
	a.mu.Lock()
	if wait := a.lockedFor(ip); wait > 0 {
		a.mu.Unlock()
		return "", 0, i18n.NewError(codeTooManyAttempts, i18n.Params{"minutes": int(wait.Minutes()) + 1})
	}
	admin := a.admin
	a.mu.Unlock()

	// se compara igual aunque el usuario no exista, para que el tiempo de
	// respuesta no delate cuales existen
	hash := dummyHash()
	userMatches := false
	if admin != nil {
		hash = []byte(admin.PasswordHash)
		userMatches = subtle.ConstantTimeCompare([]byte(username), []byte(admin.Username)) == 1
	}
	passwordMatches := bcrypt.CompareHashAndPassword(hash, []byte(password)) == nil

	a.mu.Lock()
	defer a.mu.Unlock()
	if !userMatches || !passwordMatches {
		a.failures[ip] = append(a.recentFailures(ip), a.now())
		return "", 0, i18n.NewError(codeInvalidCredentials, nil)
	}
	delete(a.failures, ip)

	ttl := sessionTTL
	if remember {
		ttl = rememberTTL
	}
	token := randomToken(32)
	a.sessions[hashToken(token)] = session{username: admin.Username, expires: a.now().Add(ttl)}
	return token, ttl, nil
}

func (a *auth) recentFailures(ip string) []time.Time {
	var recent []time.Time
	for _, at := range a.failures[ip] {
		if a.now().Sub(at) < loginFailuresWindow {
			recent = append(recent, at)
		}
	}
	return recent
}

// lockedFor dice cuanto falta para poder volver a intentar desde esa IP
func (a *auth) lockedFor(ip string) time.Duration {
	recent := a.recentFailures(ip)
	a.failures[ip] = recent
	if len(recent) < maxLoginFailures {
		return 0
	}
	return loginFailuresWindow - a.now().Sub(recent[0])
}

// sessionFor devuelve el usuario de la sesion de la request, si hay una valida
func (a *auth) sessionFor(r *http.Request) (string, bool) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		return "", false
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	key := hashToken(cookie.Value)
	current, ok := a.sessions[key]
	if !ok {
		return "", false
	}
	if a.now().After(current.expires) {
		delete(a.sessions, key)
		return "", false
	}
	return current.username, true
}

func (a *auth) logout(r *http.Request) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return
	}
	a.mu.Lock()
	delete(a.sessions, hashToken(cookie.Value))
	a.mu.Unlock()
}

// clientIP es la IP de la conexion. no se confia en X-Forwarded-For porque
// cualquiera lo puede inventar para saltarse el limite de intentos
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
