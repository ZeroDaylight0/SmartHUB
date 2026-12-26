package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// Who may talk to SmartHub:
//
//   - This PC (and the Android app, which runs the engine on the phone itself)
//     is trusted: requests from a loopback address need no password.
//   - Other devices in the network ("phone access") need the password from the
//     settings; without one set they are turned away.
//   - Web pages from other sites, open in a browser on this PC, must not be able
//     to drive SmartHub: requests that change something must be same-origin JSON,
//     and the Host header must be an address of this machine (no DNS rebinding).

const (
	sessionCookie = "smarthub_session"
	sessionTTL    = 30 * 24 * time.Hour
	secretMask    = "••••••••" // what the UI sees instead of a stored secret
	pbkdfIter     = 120_000
)

// ---------- password ----------

// hashPassword returns "pbkdf2$<iter>$<salt>$<hash>" for storing in the config.
func hashPassword(pw string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	key, _ := pbkdf2.Key(sha256.New, pw, salt, pbkdfIter, 32)
	return fmt.Sprintf("pbkdf2$%d$%s$%s", pbkdfIter, hex.EncodeToString(salt), hex.EncodeToString(key))
}

func checkPassword(stored, pw string) bool {
	var iter int
	var saltHex, keyHex string
	parts := strings.Split(stored, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2" {
		return false
	}
	if _, err := fmt.Sscan(parts[1], &iter); err != nil || iter <= 0 {
		return false
	}
	saltHex, keyHex = parts[2], parts[3]
	salt, err1 := hex.DecodeString(saltHex)
	want, err2 := hex.DecodeString(keyHex)
	if err1 != nil || err2 != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, pw, salt, iter, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

// ---------- sessions ----------

type sessionStore struct {
	mu   sync.Mutex
	List map[string]int64 `json:"sessions"` // sha256(token) -> expiry (unix)
}

var sessions = &sessionStore{List: map[string]int64{}}
var sessionsLoaded sync.Once

func tokenKey(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

func (s *sessionStore) load() {
	sessionsLoaded.Do(func() {
		s.mu.Lock()
		readState("smarthub.sessions.json", s)
		if s.List == nil {
			s.List = map[string]int64{}
		}
		s.mu.Unlock()
	})
}

func (s *sessionStore) save() { _ = writeState("smarthub.sessions.json", s) }

func (s *sessionStore) create() string {
	s.load()
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	tok := base64.RawURLEncoding.EncodeToString(b)
	s.mu.Lock()
	now := time.Now().Unix()
	for k, exp := range s.List {
		if exp < now {
			delete(s.List, k)
		}
	}
	s.List[tokenKey(tok)] = time.Now().Add(sessionTTL).Unix()
	s.save()
	s.mu.Unlock()
	return tok
}

func (s *sessionStore) valid(tok string) bool {
	if tok == "" {
		return false
	}
	s.load()
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.List[tokenKey(tok)]
	return ok && exp > time.Now().Unix()
}

func (s *sessionStore) drop(tok string) {
	s.load()
	s.mu.Lock()
	delete(s.List, tokenKey(tok))
	s.save()
	s.mu.Unlock()
}

// dropAll logs every device out, e.g. after the password was changed.
func (s *sessionStore) dropAll() {
	s.load()
	s.mu.Lock()
	s.List = map[string]int64{}
	s.save()
	s.mu.Unlock()
}

// ---------- request checks ----------

func isLoopback(r *http.Request) bool {
	// A web server on this machine (nginx, Caddy…) passing on somebody else's
	// request also connects from 127.0.0.1: that visitor needs the password.
	for _, h := range []string{"X-Forwarded-For", "X-Real-Ip", "Forwarded"} {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func hasSession(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	return err == nil && sessions.valid(c.Value)
}

// authorized: this PC, or a device that logged in with the password.
func authorized(r *http.Request) bool {
	return isLoopback(r) || (getCfg().Access.PasswordHash != "" && hasSession(r))
}

var hostName = func() string {
	h, _ := os.Hostname()
	return strings.ToLower(h)
}()

// hostAllowed rejects DNS rebinding: a page on evil.example whose name suddenly
// points at 127.0.0.1 sends "Host: evil.example". IP addresses, localhost and
// this computer's own name are fine.
func hostAllowed(r *http.Request) bool {
	h := r.Host
	if hh, _, err := net.SplitHostPort(h); err == nil {
		h = hh
	}
	h = strings.ToLower(strings.Trim(h, "[]"))
	if h == "" || net.ParseIP(h) != nil || h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	if hostName != "" {
		for _, suffix := range []string{"", ".local", ".lan", ".home", ".localdomain"} {
			if h == hostName+suffix {
				return true
			}
		}
	}
	for _, a := range getCfg().Access.Hosts {
		if strings.EqualFold(strings.TrimSpace(a), h) {
			return true
		}
	}
	// a password protects against rebinding as well: the attacker's page has no session
	return getCfg().Access.PasswordHash != "" && hasSession(r)
}

// sameOrigin: the request comes from SmartHub's own page (or from no page at all,
// such as the Android app checking that the engine is up).
func sameOrigin(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" || site == "same-site" {
		return false // same-site covers the service tabs on the neighbouring ports too
	}
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	return err == nil && strings.EqualFold(u.Host, r.Host)
}

func isWrite(r *http.Request) bool {
	return r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions
}

// guard wraps the whole UI server.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		if !hostAllowed(r) {
			http.Error(w, "SmartHub: откройте программу по IP-адресу этого компьютера (например http://192.168.1.50:8787) "+
				"или добавьте это имя в настройках в список разрешённых адресов.", http.StatusMisdirectedRequest)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r) // the page itself is public: it shows the login form when needed
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if !sameOrigin(r) {
			writeErr(w, http.StatusForbidden, fmt.Errorf("запрос с чужого сайта отклонён"))
			return
		}
		if isWrite(r) && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			// a form or text/plain POST could be sent by any web page without asking
			writeErr(w, http.StatusUnsupportedMediaType, fmt.Errorf("нужен Content-Type: application/json"))
			return
		}
		switch r.URL.Path {
		case "/api/login", "/api/logout", "/api/whoami":
			next.ServeHTTP(w, r)
			return
		}
		if !authorized(r) {
			writeErr(w, http.StatusUnauthorized, fmt.Errorf("нужен пароль"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// foreignOrigin: the request was made by a page from another host. Without this
// any web site open in the browser could use the tabs' ports to change Node-RED.
func foreignOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" || o == "null" { // "null" also comes from the service's own strict pages
		return r.Header.Get("Sec-Fetch-Site") == "cross-site"
	}
	u, err := url.Parse(o)
	return err != nil || !strings.EqualFold(u.Host, r.Host)
}

// proxyGuard protects the service tabs (openHAB, Node-RED…): only this PC or a
// device that logged in to SmartHub may use them.
func proxyGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hostAllowed(r) || !authorized(r) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte("SmartHub: сначала войдите в SmartHub с этого устройства."))
			return
		}
		if (isWrite(r) || r.Header.Get("Upgrade") != "") && foreignOrigin(r) {
			http.Error(w, "SmartHub: запрос с чужого сайта отклонён.", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ---------- login ----------

type loginLimiter struct {
	mu   sync.Mutex
	fail map[string][]time.Time
}

var limiter = &loginLimiter{fail: map[string][]time.Time{}}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// blocked: more than 8 wrong passwords from this address in 10 minutes.
func (l *loginLimiter) blocked(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	var keep []time.Time
	for _, t := range l.fail[ip] {
		if time.Since(t) < 10*time.Minute {
			keep = append(keep, t)
		}
	}
	l.fail[ip] = keep
	return len(keep) >= 8
}

func (l *loginLimiter) failed(ip string) {
	l.mu.Lock()
	l.fail[ip] = append(l.fail[ip], time.Now())
	l.mu.Unlock()
}

func setSessionCookie(w http.ResponseWriter, tok string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: tok, Path: "/", MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

func handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err)
		return
	}
	ip := clientIP(r)
	hash := getCfg().Access.PasswordHash
	if hash == "" {
		writeErr(w, 403, fmt.Errorf("пароль не задан: включите доступ с телефона и задайте пароль в настройках на компьютере"))
		return
	}
	if limiter.blocked(ip) {
		writeErr(w, 429, fmt.Errorf("слишком много попыток, подождите 10 минут"))
		return
	}
	if !checkPassword(hash, req.Password) {
		limiter.failed(ip)
		time.Sleep(700 * time.Millisecond)
		log.Printf("wrong SmartHub password from %s", ip)
		writeErr(w, 401, fmt.Errorf("неверный пароль"))
		return
	}
	setSessionCookie(w, sessions.create(), int(sessionTTL.Seconds()))
	writeJSON(w, map[string]any{"ok": true})
}

func handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		sessions.drop(c.Value)
	}
	setSessionCookie(w, "", -1)
	writeJSON(w, map[string]any{"ok": true})
}

// handleWhoami tells the page whether it may go on or must ask for the password.
func handleWhoami(w http.ResponseWriter, r *http.Request) {
	c := getCfg()
	writeJSON(w, map[string]any{
		"ok":          authorized(r),
		"local":       isLoopback(r),
		"hasPassword": c.Access.PasswordHash != "",
	})
}
