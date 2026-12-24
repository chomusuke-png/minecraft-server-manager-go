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
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"minecraft-manager/internal/i18n"
)

const (
	sessionCookie     = "msm_session"
	sessionTTL        = 12 * time.Hour
	rememberTTL       = 30 * 24 * time.Hour
	minPasswordLength = 8
	// bcrypt no acepta mas
	maxPasswordBytes    = 72
	maxLoginFailures    = 5
	loginFailuresWindow = 15 * time.Minute
	// cada cuanto se mira si "msm passwd" cambio el archivo de cuentas
	reloadEvery = time.Second
)

// bcryptCost es variable para que los tests no tarden
var bcryptCost = bcrypt.DefaultCost

// dummyHash es un hash valido de una contraseña al azar, para comparar contra
// algo con el mismo costo cuando el usuario no existe
var dummyHash = sync.OnceValue(func() []byte {
	hash, err := bcrypt.GenerateFromPassword([]byte(randomToken(16)), bcryptCost)
	if err != nil {
		panic(err)
	}
	return hash
})

type session struct {
	Username string `json:"username"`
	// la Epoch de la cuenta cuando se abrio: si cambio, la sesion ya no vale
	Epoch   string    `json:"epoch"`
	Expires time.Time `json:"expires"`
}

// auth maneja las cuentas, las sesiones y el limite de intentos
type auth struct {
	path         string
	sessionsPath string

	mu       sync.Mutex
	data     accounts
	loaded   os.FileInfo
	checked  time.Time
	sessions map[string]session // por hash del token, nunca el token
	failures map[string][]time.Time
	// codigo de un solo uso que se imprime en la consola al arrancar sin
	// cuentas: quien no ve la consola no puede reclamar el panel
	setupToken string

	now func() time.Time
}

// newAuth carga las cuentas de path. las sesiones van al lado, y si todavia
// esta el archivo de un solo administrador de antes se convierte
func newAuth(path string) (*auth, error) {
	a := &auth{
		path:         path,
		sessionsPath: filepath.Join(filepath.Dir(path), "panel_sessions.json"),
		sessions:     map[string]session{},
		failures:     map[string][]time.Time{},
		now:          time.Now,
	}
	if err := a.migrate(); err != nil {
		return nil, err
	}
	if err := a.load(); err != nil {
		return nil, err
	}
	if len(a.data.Users) == 0 {
		a.setupToken = randomToken(6)
	}

	// sin las sesiones guardadas solo hay que volver a entrar
	if data, err := os.ReadFile(a.sessionsPath); err == nil {
		stored := map[string]session{}
		if json.Unmarshal(data, &stored) == nil {
			a.sessions = stored
		}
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

// writePrivate reemplaza el archivo de una vez, para que un corte de luz no
// deje las cuentas a medio escribir
func writePrivate(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "    ")
	if err != nil {
		return err
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, data, 0600); err != nil {
		return err
	}
	if err := os.Rename(temporary, path); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	return nil
}

// needsSetup dice si todavia no hay cuentas
func (a *auth) needsSetup() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.data.Users) == 0
}

// SetupToken es el codigo a mostrar en la consola, vacio si ya hay cuentas
func (a *auth) SetupToken() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.setupToken
}

// setup crea el primer administrador. solo funciona una vez y con el codigo de
// la consola
func (a *auth) setup(token, username, password string) error {
	account, err := newUser(username, password)
	if err != nil {
		return err
	}
	account.Admin = true

	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.data.Users) > 0 {
		return i18n.NewError(codeSetupDone, nil)
	}
	if subtle.ConstantTimeCompare([]byte(token), []byte(a.setupToken)) != 1 {
		return i18n.NewError(codeSetupTokenInvalid, nil)
	}
	if err := a.save(accounts{Users: []*user{account}}); err != nil {
		return err
	}
	a.setupToken = ""
	return nil
}

// login revisa las credenciales y devuelve el token de una sesion nueva
func (a *auth) login(ip, username, password string, remember bool) (string, time.Duration, error) {
	a.mu.Lock()
	if err := a.locked(ip); err != nil {
		a.mu.Unlock()
		return "", 0, err
	}
	a.reload(true)
	// se compara igual aunque el usuario no exista, para que el tiempo de
	// respuesta no delate cuales existen
	hash := dummyHash()
	account := a.find(username)
	if account != nil {
		hash = []byte(account.PasswordHash)
	}
	a.mu.Unlock()

	matches := bcrypt.CompareHashAndPassword(hash, []byte(password)) == nil

	a.mu.Lock()
	defer a.mu.Unlock()
	if account == nil || !matches {
		a.failures[ip] = append(a.recentFailures(ip), a.now())
		return "", 0, i18n.NewError(codeInvalidCredentials, nil)
	}
	delete(a.failures, ip)

	ttl := sessionTTL
	if remember {
		ttl = rememberTTL
	}
	token := randomToken(32)
	a.sessions[hashToken(token)] = session{Username: account.Username, Epoch: account.Epoch, Expires: a.now().Add(ttl)}
	a.saveSessions()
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

// locked es el error de una IP que fallo demasiadas veces, nil si puede probar
func (a *auth) locked(ip string) error {
	recent := a.recentFailures(ip)
	a.failures[ip] = recent
	if len(recent) < maxLoginFailures {
		return nil
	}
	wait := loginFailuresWindow - a.now().Sub(recent[0])
	return i18n.NewError(codeTooManyAttempts, i18n.Params{"minutes": int(wait.Minutes()) + 1})
}

// valid devuelve la cuenta de una sesion, nil si vencio o la cuenta cambio de
// contraseña o ya no existe
func (a *auth) valid(current session) *user {
	account := a.find(current.Username)
	if account == nil || account.Epoch != current.Epoch || a.now().After(current.Expires) {
		return nil
	}
	return account
}

// sessionFor devuelve quien hace la request, si trae una sesion valida
func (a *auth) sessionFor(r *http.Request) (identity, bool) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		return identity{}, false
	}
	return a.sessionByKey(hashToken(cookie.Value))
}

// sessionByKey busca una sesion por el hash de su token, como se guarda
func (a *auth) sessionByKey(key string) (identity, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.reload(false)
	current, ok := a.sessions[key]
	if !ok {
		return identity{}, false
	}
	account := a.valid(current)
	if account == nil {
		return identity{}, false
	}
	return a.data.identity(account), true
}

func (a *auth) logout(r *http.Request) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	key := hashToken(cookie.Value)
	if _, ok := a.sessions[key]; ok {
		delete(a.sessions, key)
		a.saveSessions()
	}
}

// saveSessions guarda las sesiones para que sobrevivan a un reinicio, y de paso
// limpia las que ya no sirven. si no se puede escribir siguen valiendo hasta
// cerrar el panel
func (a *auth) saveSessions() {
	for key, current := range a.sessions {
		if a.valid(current) == nil {
			delete(a.sessions, key)
		}
	}
	_ = writePrivate(a.sessionsPath, a.sessions)
}

// changePassword cambia la contraseña de la cuenta de la request. cierra sus
// otras sesiones y deja abierta esta
func (a *auth) changePassword(r *http.Request, current, next string) error {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return i18n.NewError(codeAuthRequired, nil)
	}
	key, ip := hashToken(cookie.Value), clientIP(r)

	a.mu.Lock()
	open, ok := a.sessions[key]
	account := a.valid(open)
	if !ok || account == nil {
		a.mu.Unlock()
		return i18n.NewError(codeAuthRequired, nil)
	}
	// con el mismo limite que el login: si no, una sesion robada serviria para
	// probar contraseñas sin freno
	if err := a.locked(ip); err != nil {
		a.mu.Unlock()
		return err
	}
	username, epoch, hash := account.Username, account.Epoch, []byte(account.PasswordHash)
	a.mu.Unlock()

	if bcrypt.CompareHashAndPassword(hash, []byte(current)) != nil {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.failures[ip] = append(a.recentFailures(ip), a.now())
		return i18n.NewError(codeCurrentPasswordWrong, nil)
	}
	if next == current {
		return i18n.NewError(codePasswordSame, nil)
	}
	newHash, err := hashPassword(next)
	if err != nil {
		return err
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	changed, err := a.update(username, func(account *user) error {
		if account.Epoch != epoch {
			// un administrador la cambio mientras tanto
			return i18n.NewError(codeAuthRequired, nil)
		}
		account.setPassword(newHash, false)
		return nil
	})
	if err != nil {
		return err
	}
	open.Epoch = changed.Epoch
	a.sessions[key] = open
	a.saveSessions()
	return nil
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

func missing(err error) bool {
	return errors.Is(err, os.ErrNotExist)
}
