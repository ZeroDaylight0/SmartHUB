package main

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Device struct {
	IP       string          `json:"ip"`
	Kind     string          `json:"kind"` // tasmota | esphome | other
	Name     string          `json:"name"`
	Title    string          `json:"title"`
	Topic    string          `json:"topic,omitempty"` // Tasmota MQTT topic
	Version  string          `json:"version,omitempty"`
	Mac      string          `json:"mac,omitempty"`
	Sensors  json.RawMessage `json:"sensors,omitempty"` // Tasmota StatusSNS
	Manual   bool            `json:"manual,omitempty"`
	Online   bool            `json:"online"`
	LastSeen int64           `json:"lastSeen"`
	Known    bool            `json:"known"` // already in openHAB
	ThingUID string          `json:"thingUid,omitempty"`
	Hidden   bool            `json:"hidden,omitempty"`
}

type discState struct {
	Devices map[string]*Device `json:"devices"`
	Hidden  map[string]bool    `json:"hidden"`
}

var (
	discMu      sync.Mutex
	disc        = discState{Devices: map[string]*Device{}, Hidden: map[string]bool{}}
	discLoaded  bool
	scanRunning atomic.Bool
)

func discLoad() {
	if discLoaded {
		return
	}
	readState("smarthub.discovery.json", &disc)
	if disc.Devices == nil {
		disc.Devices = map[string]*Device{}
	}
	if disc.Hidden == nil {
		disc.Hidden = map[string]bool{}
	}
	discLoaded = true
}

func discSave() { _ = writeState("smarthub.discovery.json", disc) }

var titleRe = regexp.MustCompile(`(?is)<title>(.*?)</title>`)

var scanClient = &http.Client{
	Timeout: 2500 * time.Millisecond,
	Transport: &http.Transport{
		DialContext:       (&net.Dialer{Timeout: 1200 * time.Millisecond}).DialContext,
		DisableKeepAlives: true,
	},
}

func get(url string, limit int64) (string, http.Header, error) {
	resp, err := scanClient.Get(url)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
	return string(b), resp.Header, nil
}

// probe identifies what is running on ip:port.
func probe(ip string, port int) *Device {
	base := fmt.Sprintf("http://%s", ip)
	if port != 80 {
		base += ":" + strconv.Itoa(port)
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(ip, strconv.Itoa(port)), 700*time.Millisecond)
	if err != nil {
		return nil
	}
	conn.Close()
	d := &Device{IP: ip, Kind: "other", Online: true, LastSeen: time.Now().Unix()}
	body, hdr, err := get(base+"/", 256*1024)
	if err != nil {
		d.Title = "порт открыт, страница не отвечает"
		return d
	}
	if m := titleRe.FindStringSubmatch(body); m != nil {
		d.Title = strings.TrimSpace(html.UnescapeString(m[1]))
	}
	low := strings.ToLower(body)
	switch {
	case strings.Contains(low, "tasmota"):
		d.Kind = "tasmota"
		probeTasmota(base, d)
	case strings.Contains(low, "esphome") || strings.Contains(low, "esp-app") ||
		strings.Contains(strings.ToLower(hdr.Get("Server")), "esphome"):
		d.Kind = "esphome"
	case strings.Contains(low, "esp8266") || strings.Contains(low, "esp32") || strings.Contains(low, "arduino"):
		d.Kind = "arduino"
	}
	if d.Name == "" {
		d.Name = d.Title
	}
	if d.Name == "" {
		d.Name = ip
	}
	return d
}

func probeTasmota(base string, d *Device) {
	body, _, err := get(base+"/cm?cmnd=Status%200", 64*1024)
	if err != nil {
		return
	}
	var st struct {
		Status struct {
			DeviceName   string   `json:"DeviceName"`
			FriendlyName []string `json:"FriendlyName"`
			Topic        string   `json:"Topic"`
		} `json:"Status"`
		StatusFWR struct {
			Version string `json:"Version"`
		} `json:"StatusFWR"`
		StatusNET struct {
			Mac string `json:"Mac"`
		} `json:"StatusNET"`
		StatusSNS json.RawMessage `json:"StatusSNS"`
	}
	if json.Unmarshal([]byte(body), &st) != nil {
		return
	}
	d.Name = st.Status.DeviceName
	if d.Name == "" && len(st.Status.FriendlyName) > 0 {
		d.Name = st.Status.FriendlyName[0]
	}
	d.Topic = st.Status.Topic
	d.Version = st.StatusFWR.Version
	d.Mac = st.StatusNET.Mac
	d.Sensors = st.StatusSNS
}

// knownDevices maps "249_34" style ids and IPs to openHAB things.
// ok is false when openHAB did not answer: that says nothing about the devices.
func knownDevices() (known map[string]string, ok bool) {
	var things []struct {
		UID      string `json:"UID"`
		Label    string `json:"label"`
		Channels []struct {
			Configuration map[string]any `json:"configuration"`
		} `json:"channels"`
	}
	out := map[string]string{}
	if ohJSON("GET", "/rest/things", nil, &things) != nil {
		return nil, false
	}
	for _, t := range things {
		out["uid:"+t.UID] = t.UID
		out["label:"+t.Label] = t.UID
		for _, ch := range t.Channels {
			if s := str(ch.Configuration["stateTopic"]); s != "" {
				out["topic:"+s] = t.UID
			}
		}
	}
	return out, true
}

func markKnown(d *Device, known map[string]string) {
	id := deviceIDFromIP(d.IP)
	d.Known, d.ThingUID = false, ""
	for k, uid := range known {
		hit := false
		switch {
		case strings.HasPrefix(k, "uid:"):
			hit = strings.HasSuffix(k, ":"+id)
		case strings.HasPrefix(k, "label:"):
			// whole numbers only: 192.168.1.3 must not match a label with 192.168.1.34
			l := k[6:]
			hit = containsToken(l, d.IP) || containsToken(l, strings.ReplaceAll(id, "_", "."))
		case strings.HasPrefix(k, "topic:"):
			hit = strings.Contains(k, "_"+id+"/") || (d.Topic != "" && strings.Contains(k, "/"+d.Topic+"/"))
		}
		if hit {
			d.Known, d.ThingUID = true, uid
			return
		}
	}
}

// containsToken reports whether sub occurs in s with no digit or dot right
// before or after it.
func containsToken(s, sub string) bool {
	if sub == "" {
		return false
	}
	isPart := func(c byte) bool { return c == '.' || (c >= '0' && c <= '9') }
	for i := 0; ; {
		j := strings.Index(s[i:], sub)
		if j < 0 {
			return false
		}
		j += i
		end := j + len(sub)
		if (j == 0 || !isPart(s[j-1])) && (end == len(s) || !isPart(s[end])) {
			return true
		}
		i = j + 1
	}
}

func discList() []*Device {
	discMu.Lock()
	defer discMu.Unlock()
	discLoad()
	out := make([]*Device, 0, len(disc.Devices))
	for _, d := range disc.Devices {
		cp := *d
		cp.Hidden = disc.Hidden[d.IP]
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return ipLess(out[i].IP, out[j].IP) })
	return out
}

func ipLess(a, b string) bool {
	pa, pb := net.ParseIP(a).To4(), net.ParseIP(b).To4()
	if pa == nil || pb == nil {
		return a < b
	}
	for i := 0; i < 4; i++ {
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	return false
}

func handleDiscoveryList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"devices": discList(), "scanning": scanRunning.Load()})
}

func handleDiscoveryScan(w http.ResponseWriter, r *http.Request) {
	if !scanRunning.CompareAndSwap(false, true) {
		writeJSON(w, map[string]any{"started": false})
		return
	}
	go runScan()
	writeJSON(w, map[string]any{"started": true})
}

func runScan() {
	defer scanRunning.Store(false)
	c := getCfg()
	from, to := max(c.Discovery.From, 1), min(c.Discovery.To, 254)
	var ips []string
	for _, s := range c.Discovery.Subnets {
		s = strings.TrimSuffix(strings.TrimSpace(s), ".")
		if strings.Count(s, ".") != 2 { // only "192.168.1" style prefixes make sense here
			continue
		}
		for i := from; i <= to; i++ {
			ips = append(ips, fmt.Sprintf("%s.%d", s, i))
		}
	}
	// devices added by hand are checked too, wherever they are
	inScan := map[string]bool{}
	for _, ip := range ips {
		inScan[ip] = true
	}
	discMu.Lock()
	discLoad()
	for ip, d := range disc.Devices {
		if d.Manual && !inScan[ip] {
			ips = append(ips, ip)
		}
	}
	discMu.Unlock()
	total := len(ips)
	var done atomic.Int32
	found := map[string]*Device{}
	var fmu sync.Mutex
	jobs := make(chan string)
	var wg sync.WaitGroup
	for k := 0; k < 64; k++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ip := range jobs {
				if d := probe(ip, c.Discovery.Port); d != nil {
					fmu.Lock()
					found[ip] = d
					fmu.Unlock()
					events.publish("disc", map[string]any{"found": d})
				}
				n := done.Add(1)
				if n%16 == 0 || int(n) == total {
					events.publish("disc", map[string]any{"done": n, "total": total})
				}
			}
		}()
	}
	for _, ip := range ips {
		jobs <- ip
	}
	close(jobs)
	wg.Wait()

	known, ohOK := knownDevices()
	discMu.Lock()
	discLoad()
	mergeScan(found)
	if ohOK {
		for _, d := range disc.Devices {
			markKnown(d, known)
		}
	}
	discSave()
	discMu.Unlock()
	events.publish("disc", map[string]any{"finished": true, "count": len(found)})
}

// mergeScan puts the result of a scan into the list (discMu must be held).
// The name given to a manual device and what is known about openHAB stays.
func mergeScan(found map[string]*Device) {
	for _, d := range disc.Devices {
		d.Online = false
	}
	for ip, d := range found {
		if old := disc.Devices[ip]; old != nil {
			d.Manual = old.Manual
			d.Known, d.ThingUID = old.Known, old.ThingUID
			if old.Manual && old.Name != "" && old.Name != ip {
				d.Name = old.Name // may be typed by the user
			}
		}
		disc.Devices[ip] = d
	}
}

func handleDiscoveryManual(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IP     string `json:"ip"`
		Name   string `json:"name"`
		Remove bool   `json:"remove"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err)
		return
	}
	req.IP = strings.TrimSpace(req.IP)
	if net.ParseIP(req.IP) == nil {
		writeErr(w, 400, fmt.Errorf("неверный IP"))
		return
	}
	if req.Remove {
		discMu.Lock()
		discLoad()
		delete(disc.Devices, req.IP)
		discSave()
		discMu.Unlock()
		writeJSON(w, map[string]any{"ok": true})
		return
	}
	c := getCfg()
	d := probe(req.IP, c.Discovery.Port)
	if d == nil {
		d = &Device{IP: req.IP, Kind: "other", Name: req.IP}
	}
	d.Manual = true
	if req.Name = strings.TrimSpace(req.Name); req.Name != "" {
		d.Name = req.Name
	}
	if known, ok := knownDevices(); ok {
		markKnown(d, known)
	}
	res := *d // d belongs to the list from here on, a scan may change it
	discMu.Lock()
	discLoad()
	disc.Devices[req.IP] = d
	delete(disc.Hidden, req.IP)
	discSave()
	discMu.Unlock()
	writeJSON(w, res)
}

func setHidden(w http.ResponseWriter, r *http.Request, hide bool) {
	var req struct {
		IPs []string `json:"ips"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err)
		return
	}
	discMu.Lock()
	discLoad()
	for _, ip := range req.IPs {
		if hide {
			disc.Hidden[ip] = true
		} else {
			delete(disc.Hidden, ip)
		}
	}
	discSave()
	discMu.Unlock()
	writeJSON(w, map[string]any{"ok": true})
}

func handleDiscoveryHide(w http.ResponseWriter, r *http.Request)   { setHidden(w, r, true) }
func handleDiscoveryUnhide(w http.ResponseWriter, r *http.Request) { setHidden(w, r, false) }
