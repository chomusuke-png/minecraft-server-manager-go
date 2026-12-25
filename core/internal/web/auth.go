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
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/private"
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
	reloadEvery         = time.Second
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
	// las que se abrieron antes de que se guardara no lo tienen hasta que se usan
	Device string    `json:"device,omitempty"`
	IP     string    `json:"ip,omitempty"`
	Opened time.Time `json:"opened,omitzero"`
	Seen   time.Time `json:"seen,omitzero"`
}

// failure es un intento fallido, o uno que todavia se esta comprobando
type failure struct {
	at       time.Time
	username string
}

type auth struct {
	path         string
	sessionsPath string

	mu       sync.Mutex
	data     accounts
	loaded   os.FileInfo
	checked  time.Time
	sessions map[string]session // por hash del token, nunca el token
	failures map[string][]*failure
	twoFactor
	sessionsSaved time.Time
	// codigo de un solo uso que se imprime en la consola al arrancar sin
	// cuentas: quien no ve la consola no puede reclamar el panel
	setupToken string

	now func() time.Time
}

func newAuth(path string) (*auth, error) {
	a := &auth{
		path:         path,
		sessionsPath: filepath.Join(filepath.Dir(path), "panel_sessions.json"),
		sessions:     map[string]session{},
		failures:     map[string][]*failure{},
		twoFactor:    newTwoFactor(),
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
	if err := private.WriteFile(temporary, data); err != nil {
		return err
	}
	if err := os.Rename(temporary, path); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	return nil
}

func (a *auth) needsSetup() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.data.Users) == 0
}

func (a *auth) SetupToken() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.setupToken
}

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

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
	Code     string `json:"code"`
}

func (a *auth) login(r *http.Request, request loginRequest) (string, time.Duration, error) {
	ip := clientIP(r)
	a.mu.Lock()
	try, err := a.attempt(ip, request.Username)
	if err != nil {
		a.mu.Unlock()
		return "", 0, err
	}
	a.reload(true)
	// se compara igual aunque el usuario no exista, para que el tiempo de
	// respuesta no delate cuales existen
	hash := dummyHash()
	account := a.find(request.Username)
	if account != nil {
		hash = []byte(account.PasswordHash)
	}
	a.mu.Unlock()

	matches := bcrypt.CompareHashAndPassword(hash, []byte(request.Password)) == nil

	a.mu.Lock()
	defer a.mu.Unlock()
	if account == nil || !matches {
		return "", 0, i18n.NewError(codeInvalidCredentials, nil)
	}
	a.forgive(ip, func(each *failure) bool { return each == try })
	// recien con la contraseña correcta se sabe que tiene los dos pasos: antes
	// seria decirle a cualquiera cuales cuentas los usan
	if err := a.checkSecondStep(ip, account.Username, request.Code); err != nil {
		return "", 0, err
	}
	// solo los de esta cuenta: si no, quien tenga una entraria a ella cada tanto
	// para seguir probando contraseñas de otra
	a.forgive(ip, func(each *failure) bool { return strings.EqualFold(each.username, account.Username) })

	ttl := sessionTTL
	if request.Remember {
		ttl = rememberTTL
	}
	token := randomToken(32)
	a.sessions[hashToken(token)] = session{
		Username: account.Username, Epoch: account.Epoch, Expires: a.now().Add(ttl),
		Device: deviceOf(r), IP: ip, Opened: a.now(), Seen: a.now(),
	}
	a.saveSessions()
	return token, ttl, nil
}

func (a *auth) forgive(key string, match func(*failure) bool) {
	kept := slices.DeleteFunc(a.failures[key], match)
	if len(kept) == 0 {
		delete(a.failures, key)
		return
	}
	a.failures[key] = kept
}

// attempt cuenta el intento como fallido antes de comprobar la contraseña, y si
// era correcta se perdona. contarlo despues dejaria pasar a todos los que lleguen
// a la vez
func (a *auth) attempt(key, username string) (*failure, error) {
	if err := a.locked(key); err != nil {
		return nil, err
	}
	try := &failure{a.now(), username}
	a.failures[key] = append(a.failures[key], try)
	return try, nil
}

func (a *auth) locked(key string) error {
	a.forgive(key, func(each *failure) bool { return a.now().Sub(each.at) >= loginFailuresWindow })
	recent := a.failures[key]
	if len(recent) < maxLoginFailures {
		return nil
	}
	wait := loginFailuresWindow - a.now().Sub(recent[0].at)
	return i18n.NewError(codeTooManyAttempts, i18n.Params{"minutes": int(wait.Minutes()) + 1})
}

func (a *auth) valid(current session) *user {
	account := a.find(current.Username)
	if account == nil || account.Epoch != current.Epoch || a.now().After(current.Expires) {
		return nil
	}
	return account
}

func (a *auth) sessionFor(r *http.Request) (identity, bool) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		return identity{}, false
	}
	key := hashToken(cookie.Value)
	id, ok := a.sessionByKey(key)
	if ok {
		a.touch(key, r)
	}
	return id, ok
}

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

// si no se puede escribir siguen valiendo hasta cerrar el panel
func (a *auth) saveSessions() {
	for key, current := range a.sessions {
		if a.valid(current) == nil {
			delete(a.sessions, key)
		}
	}
	_ = writePrivate(a.sessionsPath, a.sessions)
	a.sessionsSaved = a.now()
}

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
	try, err := a.attempt(ip, account.Username)
	if err != nil {
		a.mu.Unlock()
		return err
	}
	username, epoch, hash := account.Username, account.Epoch, []byte(account.PasswordHash)
	a.mu.Unlock()

	if bcrypt.CompareHashAndPassword(hash, []byte(current)) != nil {
		return i18n.NewError(codeCurrentPasswordWrong, nil)
	}
	a.mu.Lock()
	a.forgive(ip, func(each *failure) bool { return each == try })
	a.mu.Unlock()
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

// no se confia en X-Forwarded-For porque cualquiera lo puede inventar para
// saltarse el limite de intentos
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
