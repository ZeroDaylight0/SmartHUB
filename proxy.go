package main

import (
	"context"
	"html"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Every external web UI (openHAB, Node-RED, Home Assistant...) gets its own
// local port that forwards to it. That way it can be shown inside a SmartHub
// tab even if the service forbids being framed, and all of its absolute paths,
// websockets and logins keep working.

var (
	proxyMu    sync.Mutex
	proxyPorts = map[string]int{}
	proxySrv   []*http.Server
)

func serviceProxyPorts() map[string]int {
	proxyMu.Lock()
	defer proxyMu.Unlock()
	out := map[string]int{}
	for k, v := range proxyPorts {
		out[k] = v
	}
	return out
}

func startServiceProxies() {
	c := getCfg()
	host, portS, _ := net.SplitHostPort(c.Listen)
	base, _ := strconv.Atoi(portS)
	proxyMu.Lock()
	defer proxyMu.Unlock()
	for i, s := range c.Services {
		target, err := url.Parse(s.URL)
		if err != nil || target.Host == "" {
			continue
		}
		port := base + 1 + i
		ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
		if err != nil {
			log.Printf("proxy %s: %v", s.Name, err)
			continue
		}
		origin := target.Scheme + "://" + target.Host
		rp := &httputil.ReverseProxy{
			Rewrite: func(pr *httputil.ProxyRequest) {
				pr.SetURL(target)
				pr.Out.Host = target.Host
				// The address this tab was opened by: with phone access on, the
				// listener's own address is 0.0.0.0 and useless to a browser.
				local := "http://" + pr.In.Host
				pr.Out = pr.Out.WithContext(context.WithValue(pr.Out.Context(), localKey{}, local))
				// Services check Origin/Referer against their own address. Only the
				// tab's own requests are translated: one from a foreign site keeps
				// its Origin, so the service can still turn it away.
				if strings.EqualFold(pr.In.Header.Get("Origin"), local) {
					pr.Out.Header.Set("Origin", origin)
				}
				if ref := pr.In.Header.Get("Referer"); ref == local || strings.HasPrefix(ref, local+"/") {
					pr.Out.Header.Set("Referer", origin+strings.TrimPrefix(ref, local))
				}
				dropSessionCookie(pr.Out)
			},
			FlushInterval: 100 * time.Millisecond, // event streams
			ModifyResponse: func(resp *http.Response) error {
				h := resp.Header
				h.Del("X-Frame-Options")
				if csp := h.Get("Content-Security-Policy"); csp != "" {
					var keep []string
					for _, d := range strings.Split(csp, ";") {
						if !strings.HasPrefix(strings.TrimSpace(d), "frame-ancestors") {
							keep = append(keep, d)
						}
					}
					h.Set("Content-Security-Policy", strings.Join(keep, ";"))
				}
				if loc := h.Get("Location"); loc != "" {
					local, _ := resp.Request.Context().Value(localKey{}).(string)
					if rest, ok := strings.CutPrefix(loc, origin); ok && local != "" && (rest == "" || strings.ContainsAny(rest[:1], "/?#")) {
						h.Set("Location", local+rest)
					}
				}
				return nil
			},
			ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.WriteHeader(502)
				w.Write([]byte(`<body style="background:#0b0910;color:#c9c2d6;font:14px system-ui;display:grid;place-items:center;height:90vh">` +
					`<div>Сервис ` + html.EscapeString(s.Name) + ` недоступен: ` + html.EscapeString(err.Error()) + `</div></body>`))
			},
		}
		srv := &http.Server{Handler: proxyGuard(rp)}
		proxySrv = append(proxySrv, srv)
		proxyPorts[s.ID] = port
		go srv.Serve(ln)
	}
}

type localKey struct{} // context key: how the browser addresses the proxy

// dropSessionCookie keeps the SmartHub login away from the services: browsers
// send a cookie to every port of a host.
func dropSessionCookie(r *http.Request) {
	if _, err := r.Cookie(sessionCookie); err != nil {
		return
	}
	var keep []string
	for _, line := range r.Header.Values("Cookie") {
		for _, p := range strings.Split(line, ";") {
			p = strings.TrimSpace(p)
			if name, _, _ := strings.Cut(p, "="); p != "" && strings.TrimSpace(name) != sessionCookie {
				keep = append(keep, p)
			}
		}
	}
	r.Header.Del("Cookie")
	if len(keep) > 0 {
		r.Header.Set("Cookie", strings.Join(keep, "; "))
	}
}

func restartServiceProxies() {
	proxyMu.Lock()
	for _, s := range proxySrv {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		if s.Shutdown(ctx) != nil {
			s.Close() // event streams never end on their own
		}
		cancel()
	}
	proxySrv = nil
	proxyPorts = map[string]int{}
	proxyMu.Unlock()
	startServiceProxies()
}
