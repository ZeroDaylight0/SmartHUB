package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed all:web/dist
var webFS embed.FS

var version = "1.3.1"

func main() {
	exe, _ := os.Executable()
	baseDir = filepath.Dir(exe)
	if strings.Contains(baseDir, "go-build") { // `go run` during development
		baseDir, _ = os.Getwd()
	}
	if d := os.Getenv("SMARTHUB_HOME"); d != "" { // the Android app keeps its data in its own folder
		baseDir = d
	}
	useDNS(os.Getenv("SMARTHUB_DNS"))
	logFile, err := os.OpenFile(filepath.Join(baseDir, "smarthub.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err == nil {
		log.SetOutput(io.MultiWriter(os.Stdout, logFile))
	}
	if err := loadConfig(); err != nil {
		log.Printf("config error: %v (using defaults)", err)
	}
	c := getCfg()

	ln, err := net.Listen("tcp", c.Listen)
	if err != nil {
		// most likely SmartHub is already running: just open its window
		log.Printf("listen %s: %v, opening existing instance", c.Listen, err)
		if os.Getenv("SMARTHUB_NOWINDOW") != "" {
			os.Exit(0)
		}
		openWindow("http://" + localAddr(c.Listen))
		os.Exit(0)
	}

	startMQTT()
	go ohEventLoop()
	startServiceProxies()

	mux := http.NewServeMux()
	routes(mux)
	dist, _ := fs.Sub(webFS, "web/dist")
	files := http.FileServer(http.FS(dist))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})

	url := "http://" + localAddr(ln.Addr().String())
	log.Printf("SmartHub %s on %s", version, url)
	if os.Getenv("SMARTHUB_NOWINDOW") != "" {
		log.Fatal(http.Serve(ln, guard(gzipMiddleware(mux))))
	}
	go func() { log.Fatal(http.Serve(ln, guard(gzipMiddleware(mux)))) }()
	openWindow(url)
}

// ---------- window ----------

func openBrowser(url string) {
	if runtime.GOOS != "windows" {
		_ = exec.Command("xdg-open", url).Start()
		return
	}
	candidates := []string{
		os.Getenv("ProgramFiles(x86)") + `\Microsoft\Edge\Application\msedge.exe`,
		os.Getenv("ProgramFiles") + `\Microsoft\Edge\Application\msedge.exe`,
		os.Getenv("ProgramFiles") + `\Google\Chrome\Application\chrome.exe`,
		os.Getenv("ProgramFiles(x86)") + `\Google\Chrome\Application\chrome.exe`,
		os.Getenv("LocalAppData") + `\Google\Chrome\Application\chrome.exe`,
	}
	profile := filepath.Join(os.Getenv("LocalAppData"), "SmartHub", "browser")
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			err := exec.Command(p, "--app="+url, "--user-data-dir="+profile,
				"--window-size=1440,900", "--no-first-run", "--disable-features=Translate").Start()
			if err == nil {
				return
			}
		}
	}
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// browserMode: open the UI in Edge/Chrome and exit once no window is left.
func browserMode(url string) {
	openBrowser(url)
	idleWatchdog()
}

// The app has no console window: it exits on its own a while after the last
// SmartHub window was closed.
var liveClients atomic.Int32
var lastSeen atomic.Int64

func idleWatchdog() {
	lastSeen.Store(time.Now().Unix() + 60) // grace period while the window opens
	for range time.Tick(5 * time.Second) {
		if liveClients.Load() > 0 {
			lastSeen.Store(time.Now().Unix())
			continue
		}
		if time.Now().Unix()-lastSeen.Load() > 25 {
			log.Printf("no windows open, exiting")
			os.Exit(0)
		}
	}
}

// ---------- event stream to the browser ----------

type hub struct {
	mu      sync.Mutex
	clients map[chan []byte]struct{}
}

var events = &hub{clients: map[chan []byte]struct{}{}}

func (h *hub) publish(kind string, data any) {
	b, _ := json.Marshal(map[string]any{"k": kind, "d": data})
	h.mu.Lock()
	for ch := range h.clients {
		select {
		case ch <- b:
		default: // slow client: drop instead of blocking everyone
		}
	}
	h.mu.Unlock()
}

func handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "stream unsupported", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	ch := make(chan []byte, 256)
	events.mu.Lock()
	events.clients[ch] = struct{}{}
	events.mu.Unlock()
	liveClients.Add(1)
	defer func() {
		events.mu.Lock()
		delete(events.clients, ch)
		events.mu.Unlock()
		liveClients.Add(-1)
		lastSeen.Store(time.Now().Unix())
	}()
	fmt.Fprintf(w, "retry: 2000\n\n")
	fl.Flush()
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case b := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", b)
			fl.Flush()
		case <-ping.C:
			fmt.Fprintf(w, ": ping\n\n")
			fl.Flush()
		}
	}
}

// ---------- helpers ----------

// localAddr turns a listen address into one this PC can open: 0.0.0.0 / :: become 127.0.0.1.
func localAddr(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return listen
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

// lanAddrs lists the addresses a phone in the same network can use to reach SmartHub.
// Empty when SmartHub only listens on this PC.
func lanAddrs(listen string) []string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return nil
	}
	if ip := net.ParseIP(host); host != "" && (ip == nil || !ip.IsUnspecified()) {
		if ip != nil && ip.IsLoopback() || host == "localhost" {
			return nil
		}
		return []string{net.JoinHostPort(host, port)}
	}
	var out []string
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
				out = append(out, net.JoinHostPort(n.IP.String(), port))
			}
		}
	}
	return out
}

func writeJSON(w http.ResponseWriter, v any) {
	b, err := json.Marshal(v)
	if err != nil { // say so instead of sending an empty 200
		log.Printf("json: %v", err)
		writeErr(w, 500, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(append(b, '\n'))
}

func writeErr(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(v)
}

// uniqueServiceIDs gives every service tab its own id: two tabs with the same
// id would share one proxy port and break the tab list.
func uniqueServiceIDs(list []Service) {
	seen := map[string]bool{}
	for i := range list {
		id := list[i].ID
		if id == "" {
			id = "svc"
		}
		base := id
		for n := 2; seen[id]; n++ {
			id = fmt.Sprintf("%s%d", base, n)
		}
		seen[id] = true
		list[i].ID = id
	}
}

func routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/events", handleEvents)
	mux.HandleFunc("GET /api/config", func(w http.ResponseWriter, r *http.Request) {
		c := getCfg()
		writeJSON(w, map[string]any{
			"config": c.public(), "version": version, "proxies": serviceProxyPorts(), "lan": lanAddrs(c.Listen),
			"hasPassword": c.Access.PasswordHash != "", "local": isLoopback(r),
		})
	})
	// the whole config with its secrets, for "Экспорт настроек"
	mux.HandleFunc("GET /api/config/export", func(w http.ResponseWriter, r *http.Request) {
		c := getCfg()
		c.Access.PasswordHash = ""
		w.Header().Set("Content-Disposition", `attachment; filename="smarthub.config.json"`)
		writeJSON(w, c)
	})
	mux.HandleFunc("POST /api/login", handleLogin)
	mux.HandleFunc("POST /api/logout", handleLogout)
	mux.HandleFunc("GET /api/whoami", handleWhoami)
	mux.HandleFunc("PUT /api/config", func(w http.ResponseWriter, r *http.Request) {
		c := defaultConfig()
		if err := readJSON(r, c); err != nil {
			writeErr(w, 400, err)
			return
		}
		if _, _, err := net.SplitHostPort(c.Listen); err != nil {
			writeErr(w, 400, fmt.Errorf("неверный адрес сервера %q: нужен вид 127.0.0.1:8787", c.Listen))
			return
		}
		if c.MQTT.Port <= 0 || c.MQTT.Port > 65535 {
			writeErr(w, 400, fmt.Errorf("неверный порт MQTT: %d", c.MQTT.Port))
			return
		}
		uniqueServiceIDs(c.Services)
		old := getCfg()
		pwChanged := c.mergeSecrets(old)
		if err := setCfg(c); err != nil {
			writeErr(w, 500, err)
			return
		}
		if !reflect.DeepEqual(old.MQTT, c.MQTT) {
			restartMQTT()
		}
		if old.OpenHAB.URL != c.OpenHAB.URL || old.OpenHAB.Token != c.OpenHAB.Token {
			clearHistCache()
			restartOHStream()
		}
		if pwChanged {
			sessions.dropAll() // a new password logs every device out
		}
		// a restart breaks the live connections of the open service tabs: only when needed
		if old.Listen != c.Listen || !reflect.DeepEqual(old.Services, c.Services) {
			restartServiceProxies()
		}
		writeJSON(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"mqtt": mqttConnected(), "openhab": ohOnline.Load()})
	})

	// openHAB
	mux.HandleFunc("GET /api/oh/dashboard", handleDashboard)
	mux.HandleFunc("GET /api/oh/history", handleHistory)
	mux.HandleFunc("POST /api/oh/command", handleCommand)
	mux.HandleFunc("GET /api/oh/persistence", handlePersistence)

	// MQTT
	mux.HandleFunc("GET /api/mqtt/topics", handleTopics)
	mux.HandleFunc("GET /api/mqtt/topic", handleTopic)
	mux.HandleFunc("POST /api/mqtt/publish", handlePublish)
	mux.HandleFunc("POST /api/mqtt/clear", handleClearRetained)

	// auto-add
	mux.HandleFunc("POST /api/wizard/plan", handleWizardPlan)
	mux.HandleFunc("POST /api/wizard/apply", handleWizardApply)
	mux.HandleFunc("GET /api/nodered/flows", handleNRFlows)

	// discovery
	mux.HandleFunc("GET /api/discovery", handleDiscoveryList)
	mux.HandleFunc("POST /api/discovery/scan", handleDiscoveryScan)
	mux.HandleFunc("POST /api/discovery/manual", handleDiscoveryManual)
	mux.HandleFunc("POST /api/discovery/hide", handleDiscoveryHide)
	mux.HandleFunc("POST /api/discovery/unhide", handleDiscoveryUnhide)
}
