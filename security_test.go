package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func withConfig(t *testing.T, mod func(c *Config)) {
	t.Helper()
	baseDir = t.TempDir()
	c := defaultConfig()
	if mod != nil {
		mod(c)
	}
	cfgMu.Lock()
	old := cfg
	cfg = c
	cfgMu.Unlock()
	sessions = &sessionStore{List: map[string]int64{}}
	t.Cleanup(func() {
		cfgMu.Lock()
		cfg = old
		cfgMu.Unlock()
	})
}

func TestPasswordHash(t *testing.T) {
	h := hashPassword("секрет123")
	if !checkPassword(h, "секрет123") {
		t.Fatal("right password rejected")
	}
	if checkPassword(h, "секрет124") || checkPassword("", "x") || checkPassword("pbkdf2$x$y$z", "x") {
		t.Fatal("wrong password accepted")
	}
}

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
}

func do(h http.Handler, method, path, remote, host string, hdr map[string]string) int {
	r := httptest.NewRequest(method, path, strings.NewReader("{}"))
	r.RemoteAddr = remote
	r.Host = host
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code
}

func TestGuard(t *testing.T) {
	withConfig(t, nil)
	g := guard(okHandler())
	const local, lan = "127.0.0.1:5000", "192.168.1.77:5000"
	json := map[string]string{"Content-Type": "application/json"}

	cases := []struct {
		name         string
		method, path string
		remote, host string
		hdr          map[string]string
		want         int
	}{
		{"own page reads", "GET", "/api/config", local, "127.0.0.1:8787", nil, 200},
		{"own page writes json", "POST", "/api/mqtt/publish", local, "127.0.0.1:8787",
			map[string]string{"Content-Type": "application/json", "Origin": "http://127.0.0.1:8787"}, 200},
		{"android engine check", "GET", "/api/status", local, "127.0.0.1:8787", nil, 200},
		{"vite dev server", "GET", "/api/config", local, "localhost:5173", map[string]string{"Origin": "http://localhost:5173"}, 200},
		{"other site, text/plain", "POST", "/api/mqtt/publish", local, "127.0.0.1:8787",
			map[string]string{"Content-Type": "text/plain", "Origin": "https://evil.example"}, 403},
		{"other site, no origin, text/plain", "POST", "/api/mqtt/publish", local, "127.0.0.1:8787",
			map[string]string{"Content-Type": "text/plain"}, 415},
		{"cross-site fetch metadata", "GET", "/api/config", local, "127.0.0.1:8787",
			map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
		{"service tab on the next port", "POST", "/api/oh/command", local, "127.0.0.1:8787",
			map[string]string{"Content-Type": "application/json", "Origin": "http://127.0.0.1:8788", "Sec-Fetch-Site": "same-site"}, 403},
		{"dns rebinding", "GET", "/api/config", local, "evil.example:8787", nil, 421},
		{"phone without password", "GET", "/api/config", lan, "192.168.1.50:8787", nil, 401},
		{"phone may ask who it is", "GET", "/api/whoami", lan, "192.168.1.50:8787", nil, 200},
		{"phone gets the page", "GET", "/", lan, "192.168.1.50:8787", nil, 200},
		{"json put", "PUT", "/api/config", local, "127.0.0.1:8787", json, 200},
	}
	for _, c := range cases {
		if got := do(g, c.method, c.path, c.remote, c.host, c.hdr); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

func TestPhoneLogin(t *testing.T) {
	withConfig(t, func(c *Config) { c.Access.PasswordHash = hashPassword("hunter22") })
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", handleLogin)
	mux.Handle("GET /api/config", okHandler())
	g := guard(mux)
	const lan, host = "192.168.1.77:5000", "192.168.1.50:8787"

	login := func(pw string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"password":"`+pw+`"}`))
		r.RemoteAddr, r.Host = lan, host
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		return w
	}
	if w := login("wrong"); w.Code != 401 {
		t.Fatalf("wrong password: %d", w.Code)
	}
	w := login("hunter22")
	if w.Code != 200 {
		t.Fatalf("login failed: %d %s", w.Code, w.Body)
	}
	cookie := w.Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("session cookie must be HttpOnly and SameSite=Strict")
	}

	r := httptest.NewRequest("GET", "/api/config", nil)
	r.RemoteAddr, r.Host = lan, host
	r.AddCookie(cookie)
	rec := httptest.NewRecorder()
	g.ServeHTTP(rec, r)
	if rec.Code != 200 {
		t.Fatalf("with session: %d", rec.Code)
	}

	// any name works once logged in (the password protects against rebinding too)
	r = httptest.NewRequest("GET", "/api/config", nil)
	r.RemoteAddr, r.Host = lan, "my-pc.example:8787"
	r.AddCookie(cookie)
	rec = httptest.NewRecorder()
	g.ServeHTTP(rec, r)
	if rec.Code != 200 {
		t.Fatalf("named host with session: %d", rec.Code)
	}

	sessions.dropAll()
	r = httptest.NewRequest("GET", "/api/config", nil)
	r.RemoteAddr, r.Host = lan, host
	r.AddCookie(cookie)
	rec = httptest.NewRecorder()
	g.ServeHTTP(rec, r)
	if rec.Code != 401 {
		t.Fatalf("after logout everywhere: %d", rec.Code)
	}
}

func TestSecretsAreMasked(t *testing.T) {
	c := *defaultConfig()
	c.OpenHAB.Token = "oh.secret"
	c.MQTT.Password = "mq-secret"
	c.Access.PasswordHash = hashPassword("pw")
	p := c.public()
	if p.OpenHAB.Token != secretMask || p.MQTT.Password != secretMask || p.Access.PasswordHash != "" {
		t.Fatalf("secrets leak: %+v", p)
	}

	// the page sends the mask back: stored values stay
	in := p
	if in.mergeSecrets(c) {
		t.Fatal("password reported as changed")
	}
	if in.OpenHAB.Token != "oh.secret" || in.MQTT.Password != "mq-secret" || in.Access.PasswordHash != c.Access.PasswordHash {
		t.Fatalf("secrets lost: %+v", in)
	}

	// new values replace them, a new password is hashed
	in = p
	in.OpenHAB.Token = "new"
	in.Access.Password = "newpass"
	if !in.mergeSecrets(c) || in.OpenHAB.Token != "new" || !checkPassword(in.Access.PasswordHash, "newpass") || in.Access.Password != "" {
		t.Fatalf("update failed: %+v", in.Access)
	}

	in = p
	in.Access.ClearPassword = true
	if !in.mergeSecrets(c) || in.Access.PasswordHash != "" {
		t.Fatal("password not cleared")
	}
}

func TestProxyGuard(t *testing.T) {
	withConfig(t, nil)
	g := proxyGuard(okHandler())
	if got := do(g, "GET", "/", "127.0.0.1:1", "127.0.0.1:8788", nil); got != 200 {
		t.Fatalf("local: %d", got)
	}
	if got := do(g, "GET", "/", "192.168.1.77:1", "192.168.1.50:8788", nil); got != 401 {
		t.Fatalf("phone without session: %d", got)
	}
}
