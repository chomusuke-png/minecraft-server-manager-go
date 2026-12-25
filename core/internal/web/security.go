package web

import (
	"crypto/rand"
	"encoding/base32"
	"net/http"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"rsc.io/qr"

	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/totp"
)

const (
	twoFactorIssuer = "Block Machine"
	recoveryCodes   = 10
	// lo que hay para escanear el QR y escribir el primer codigo
	enrollTTL = 15 * time.Minute
	// cuanto puede atrasarse "ultima vez", para no escribir el archivo en cada
	// pedido
	seenEvery     = time.Minute
	seenSaveEvery = 10 * time.Minute
	maxDevice     = 300
)

type enrollment struct {
	secret  string
	expires time.Time
}

type twoFactor struct {
	// por sesion: la clave recien se guarda al comprobar que la app funciona
	enrolling map[string]enrollment
	// el ultimo codigo usado de cada cuenta
	lastStep map[string]int64
}

func newTwoFactor() twoFactor {
	return twoFactor{enrolling: map[string]enrollment{}, lastStep: map[string]int64{}}
}

func (u *user) removeTwoFactor() {
	u.TOTPSecret, u.RecoveryCodes = "", nil
}

func deviceOf(r *http.Request) string {
	device := []rune(r.UserAgent())
	return string(device[:min(len(device), maxDevice)])
}

func (a *auth) touch(key string, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	current, ok := a.sessions[key]
	if !ok || a.now().Sub(current.Seen) < seenEvery {
		return
	}
	current.Seen, current.Device, current.IP = a.now(), deviceOf(r), a.clientIP(r)
	a.sessions[key] = current
	if a.now().Sub(a.sessionsSaved) >= seenSaveEvery {
		a.saveSessions()
	}
}

// las que fallan se cuentan tambien por cuenta: quien ya sabe la contraseña
// podria probar codigos desde muchas direcciones
func secondStepKey(username string) string { return "code:" + strings.ToLower(username) }

func (a *auth) checkSecondStep(ip, username, code string) error {
	account := a.find(username)
	if account == nil {
		return i18n.NewError(codeInvalidCredentials, nil)
	}
	if account.TOTPSecret == "" {
		return nil
	}
	code = strings.Map(func(char rune) rune {
		if char == ' ' || char == '-' {
			return -1
		}
		return char
	}, strings.ToLower(code))
	if code == "" {
		return i18n.NewError(codeSecondStepRequired, nil)
	}
	if err := a.locked(secondStepKey(username)); err != nil {
		return err
	}
	name := strings.ToLower(account.Username)
	if step, ok := totp.Check(account.TOTPSecret, code, a.now(), a.lastStep[name]); ok {
		a.lastStep[name] = step
		delete(a.failures, secondStepKey(username))
		return nil
	}
	if hash := hashToken(code); slices.Contains(account.RecoveryCodes, hash) {
		_, err := a.update(account.Username, func(account *user) error {
			account.RecoveryCodes = slices.DeleteFunc(slices.Clone(account.RecoveryCodes), func(each string) bool { return each == hash })
			return nil
		})
		if err == nil {
			delete(a.failures, secondStepKey(username))
		}
		return err
	}
	for _, key := range []string{ip, secondStepKey(username)} {
		a.failures[key] = append(a.failures[key], &failure{a.now(), account.Username})
	}
	return i18n.NewError(codeSecondStepInvalid, nil)
}

func newRecoveryCodes() (codes, hashes []string) {
	for range recoveryCodes {
		buffer := make([]byte, 10)
		_, _ = rand.Read(buffer)
		code := strings.ToLower(base32.StdEncoding.EncodeToString(buffer))[:12]
		hashes = append(hashes, hashToken(code))
		codes = append(codes, code[:4]+"-"+code[4:8]+"-"+code[8:])
	}
	return codes, hashes
}

// confirmed pide la contraseña, y el codigo si ya lo usa, antes de tocar como se
// entra a la cuenta: con una sesion robada no alcanza
func (a *auth) confirmed(r *http.Request, password, code string) (*user, error) {
	ip, username := a.clientIP(r), who(r).username
	a.mu.Lock()
	try, err := a.attempt(ip, username)
	if err != nil {
		a.mu.Unlock()
		return nil, err
	}
	a.reload(true)
	account := a.find(username)
	a.mu.Unlock()
	if account == nil {
		return nil, i18n.NewError(codeAuthRequired, nil)
	}
	matches := bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), []byte(password)) == nil

	a.mu.Lock()
	defer a.mu.Unlock()
	if !matches {
		return nil, i18n.NewError(codeCurrentPasswordWrong, nil)
	}
	a.forgive(ip, func(each *failure) bool { return each == try })
	return account, a.checkSecondStep(ip, username, code)
}

func sessionKey(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return hashToken(cookie.Value)
}

// con esto se nombra una sesion en el panel: su clave es lo que la identifica en
// el archivo y no hace falta mostrarla
func publicSessionID(key string) string { return hashToken("id:" + key)[:16] }

type sessionView struct {
	ID      string    `json:"id"`
	Current bool      `json:"current"`
	Device  string    `json:"device"`
	IP      string    `json:"ip"`
	Opened  time.Time `json:"opened,omitzero"`
	Seen    time.Time `json:"seen,omitzero"`
}

func (a *auth) ownSessions(username, current string) []sessionView {
	views := []sessionView{}
	for key, each := range a.sessions {
		if !strings.EqualFold(each.Username, username) || a.valid(each) == nil {
			continue
		}
		views = append(views, sessionView{publicSessionID(key), key == current, each.Device, each.IP, each.Opened, each.Seen})
	}
	slices.SortFunc(views, func(a, b sessionView) int {
		if a.Current != b.Current {
			if a.Current {
				return -1
			}
			return 1
		}
		if order := b.Seen.Compare(a.Seen); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	return views
}

func (s *Server) handleSecurity(w http.ResponseWriter, r *http.Request) {
	username := who(r).username
	s.auth.mu.Lock()
	view := map[string]any{"sessions": s.auth.ownSessions(username, sessionKey(r)), "twoFactor": false, "recoveryLeft": 0}
	if account := s.auth.find(username); account != nil {
		view["twoFactor"], view["recoveryLeft"] = account.TOTPSecret != "", len(account.RecoveryCodes)
	}
	s.auth.mu.Unlock()
	writeJSON(w, http.StatusOK, view)
}

func (a *auth) closeSessions(username string, match func(key string) bool) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	closed := 0
	for key, each := range a.sessions {
		if strings.EqualFold(each.Username, username) && match(key) {
			delete(a.sessions, key)
			closed++
		}
	}
	if closed > 0 {
		a.saveSessions()
	}
	return closed
}

func (s *Server) handleCloseSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.auth.closeSessions(who(r).username, func(key string) bool { return publicSessionID(key) == id }) == 0 {
		writeError(w, r, i18n.NewError(codeSessionNotFound, nil))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCloseOtherSessions(w http.ResponseWriter, r *http.Request) {
	current := sessionKey(r)
	s.auth.closeSessions(who(r).username, func(key string) bool { return key != current })
	w.WriteHeader(http.StatusNoContent)
}

type confirmBody struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

func (s *Server) handleStartTwoFactor(w http.ResponseWriter, r *http.Request) {
	var body confirmBody
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	account, err := s.auth.confirmed(r, body.Password, body.Code)
	if err == nil && account.TOTPSecret != "" {
		err = i18n.NewError(codeTwoFactorOn, nil)
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	secret := totp.NewSecret()
	drawn, err := qr.Encode(totp.URL(twoFactorIssuer, account.Username, secret), qr.M)
	if err != nil {
		writeError(w, r, err)
		return
	}
	s.auth.mu.Lock()
	for key, each := range s.auth.enrolling {
		if s.auth.now().After(each.expires) {
			delete(s.auth.enrolling, key)
		}
	}
	s.auth.enrolling[sessionKey(r)] = enrollment{secret, s.auth.now().Add(enrollTTL)}
	s.auth.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"secret": secret, "qr": qrRows(drawn)})
}

func qrRows(drawn *qr.Code) []string {
	rows := make([]string, drawn.Size)
	for y := range rows {
		row := make([]byte, drawn.Size)
		for x := range row {
			row[x] = '0'
			if drawn.Black(x, y) {
				row[x] = '1'
			}
		}
		rows[y] = string(row)
	}
	return rows
}

func (s *Server) handleConfirmTwoFactor(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code string `json:"code"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	codes, err := s.auth.enableTwoFactor(who(r).username, sessionKey(r), strings.ReplaceAll(body.Code, " ", ""))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recoveryCodes": codes})
}

func (a *auth) enableTwoFactor(username, key, code string) ([]string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	started, ok := a.enrolling[key]
	if !ok || a.now().After(started.expires) {
		return nil, i18n.NewError(codeTwoFactorNotStarted, nil)
	}
	step, ok := totp.Check(started.secret, code, a.now(), 0)
	if !ok {
		return nil, i18n.NewError(codeSecondStepInvalid, nil)
	}
	codes, hashes := newRecoveryCodes()
	_, err := a.update(username, func(account *user) error {
		if account.TOTPSecret != "" {
			return i18n.NewError(codeTwoFactorOn, nil)
		}
		account.TOTPSecret, account.RecoveryCodes = started.secret, hashes
		return nil
	})
	if err != nil {
		return nil, err
	}
	delete(a.enrolling, key)
	a.lastStep[strings.ToLower(username)] = step
	return codes, nil
}

func (s *Server) changeTwoFactor(w http.ResponseWriter, r *http.Request, change func(*user)) bool {
	var body confirmBody
	err := readJSON(w, r, &body)
	if err == nil {
		_, err = s.auth.confirmed(r, body.Password, body.Code)
	}
	if err == nil {
		s.auth.mu.Lock()
		_, err = s.auth.update(who(r).username, func(account *user) error {
			if account.TOTPSecret == "" {
				return i18n.NewError(codeTwoFactorOff, nil)
			}
			change(account)
			return nil
		})
		s.auth.mu.Unlock()
	}
	if err != nil {
		writeError(w, r, err)
	}
	return err == nil
}

func (s *Server) handleNewRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	codes, hashes := newRecoveryCodes()
	if s.changeTwoFactor(w, r, func(account *user) { account.RecoveryCodes = hashes }) {
		writeJSON(w, http.StatusOK, map[string]any{"recoveryCodes": codes})
	}
}

func (s *Server) handleRemoveTwoFactor(w http.ResponseWriter, r *http.Request) {
	if s.changeTwoFactor(w, r, (*user).removeTwoFactor) {
		w.WriteHeader(http.StatusNoContent)
	}
}
