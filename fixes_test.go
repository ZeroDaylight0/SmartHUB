package main

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type fakeMsg struct {
	topic, payload string
	retained       bool
}

func (m fakeMsg) Duplicate() bool   { return false }
func (m fakeMsg) Qos() byte         { return 0 }
func (m fakeMsg) Retained() bool    { return m.retained }
func (m fakeMsg) Topic() string     { return m.topic }
func (m fakeMsg) MessageID() uint16 { return 0 }
func (m fakeMsg) Payload() []byte   { return []byte(m.payload) }
func (m fakeMsg) Ack()              {}

func readTopic(t *testing.T, topic string) map[string]any {
	t.Helper()
	w := httptest.NewRecorder()
	handleTopic(w, httptest.NewRequest("GET", "/api/mqtt/topic?t="+topic, nil))
	var res map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("%v: %q", err, w.Body.String())
	}
	return res
}

// "nan" is a number for ParseFloat but not for JSON: the topic could not be opened.
func TestNaNPayload(t *testing.T) {
	for _, p := range []string{"21.5", "nan", "inf", "22"} {
		onMessage(nil, fakeMsg{topic: "test/nan", payload: p})
	}
	if h := readTopic(t, "test/nan")["hist"].([]any); len(h) != 2 {
		t.Fatalf("history: %v", h)
	}
}

func TestRetainedStaysAfterLiveMessage(t *testing.T) {
	onMessage(nil, fakeMsg{topic: "test/ret", payload: "a", retained: true})
	onMessage(nil, fakeMsg{topic: "test/ret", payload: "b"})
	if r := readTopic(t, "test/ret"); r["r"] != true || r["p"] != "b" {
		t.Fatalf("topic: %v", r)
	}
	onMessage(nil, fakeMsg{topic: "test/ret", payload: ""})
	if r := readTopic(t, "test/ret"); r["missing"] != true {
		t.Fatalf("cleared topic still there: %v", r)
	}
}

func TestHistorySkipsNaN(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"data":[{"time":1000,"state":"1"},{"time":2000,"state":"NaN"},{"time":3000,"state":"3"}]}`)
	}))
	defer srv.Close()
	setTestConfig(t, func(c *Config) { c.OpenHAB.URL = srv.URL })
	w := httptest.NewRecorder()
	handleHistory(w, httptest.NewRequest("GET", "/api/oh/history?range=1h&items=NaN_item", nil))
	var res map[string][][2]float64
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || len(res["NaN_item"]) != 2 {
		t.Fatalf("%v: %q", err, w.Body.String())
	}
}

func inTempDir(t *testing.T) {
	setTestConfig(t, nil)
	old := baseDir
	baseDir = t.TempDir()
	t.Cleanup(func() { baseDir = old })
}

func TestBrokenConfigIsKept(t *testing.T) {
	inTempDir(t)
	broken := `{"openhab": {"token": "oh.secret"},`
	os.WriteFile(cfgPath(), []byte(broken), 0600)
	if err := loadConfig(); err == nil {
		t.Fatal("broken config accepted")
	}
	c := getCfg()
	if err := setCfg(&c); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(baseDir, "smarthub.config.broken.json"))
	if string(b) != broken {
		t.Fatalf("copy: %q", b)
	}
	if left, _ := filepath.Glob(filepath.Join(baseDir, "*.tmp")); len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}
}

func TestConfigWithBOM(t *testing.T) {
	inTempDir(t)
	os.WriteFile(cfgPath(), []byte("\xef\xbb\xbf"+`{"mqtt": {"host": "broker.lan"}}`), 0600)
	if err := loadConfig(); err != nil || getCfg().MQTT.Host != "broker.lan" {
		t.Fatalf("%v %s", err, getCfg().MQTT.Host)
	}
}

func TestMergeScanKeepsUserData(t *testing.T) {
	discMu.Lock()
	defer discMu.Unlock()
	old := disc
	defer func() { disc = old }()
	disc = discState{Devices: map[string]*Device{
		"192.168.1.5": {IP: "192.168.1.5", Name: "Котёл", Manual: true, Known: true, ThingUID: "mqtt:topic:b:1_5"},
		"192.168.1.6": {IP: "192.168.1.6", Name: "Gone", Manual: true, Online: true},
	}}
	mergeScan(map[string]*Device{"192.168.1.5": {IP: "192.168.1.5", Name: "Tasmota", Online: true}})
	d := disc.Devices["192.168.1.5"]
	if d.Name != "Котёл" || !d.Manual || !d.Known || d.ThingUID == "" || !d.Online {
		t.Fatalf("scanned: %+v", d)
	}
	if disc.Devices["192.168.1.6"].Online {
		t.Fatal("a manual device that did not answer is shown online")
	}
}

func TestBrokerIDExactHost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `[{"id":"right","type":"mqtt-broker","broker":"mqtt://192.168.1.1:1883"},
			{"id":"wrong","type":"mqtt-broker","broker":"192.168.1.10"}]`)
	}))
	defer srv.Close()
	setTestConfig(t, func(c *Config) { c.NodeRED.URL = srv.URL; c.MQTT.Host = "192.168.1.1" })
	if id, err := brokerID(); err != nil || id != "right" {
		t.Fatalf("%s %v", id, err)
	}
}

// Pressing "create" twice with "new flow" used to make a second flow.
func TestNewFlowIsNotCreatedTwice(t *testing.T) {
	created := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			created++
		}
		io.WriteString(w, `[{"id":"b","type":"mqtt-broker","broker":"x"},{"id":"c","type":"comment","z":"f9","name":"--- Счётчик 192.168.1.34 (SmartHub) ---"}]`)
	}))
	defer srv.Close()
	setTestConfig(t, func(c *Config) { c.NodeRED.URL = srv.URL })
	req := wizardReq()
	req.NodeRED.FlowID, req.NodeRED.SourceTopic = "new", "tele/x/SENSOR"
	req.Values[0].JSONPath = "V"
	if msg, err := nodeRedAddDevice(req); err != nil || created != 0 || !strings.Contains(msg, "f9") {
		t.Fatalf("%q %v, created %d", msg, err, created)
	}
}

func TestPlanNeedsFlow(t *testing.T) {
	withOH(t, newFakeOH(t))
	req := wizardReq()
	req.NodeRED.Enabled, req.NodeRED.SourceTopic = true, "tele/x/SENSOR"
	if _, err := buildPlan(req); err == nil || !strings.Contains(err.Error(), "поток") {
		t.Fatalf("no flow: %v", err)
	}
}

func TestCardOrderIsStable(t *testing.T) {
	c := comp{Slots: map[string][]comp{}}
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		c.Slots[n] = []comp{{Component: "oh-label-card", Config: map[string]any{"item": n}}}
	}
	for i := 0; i < 20; i++ {
		var out []dashCard
		collectCards(c, "", &out)
		s := ""
		for _, x := range out {
			s += x.Item
		}
		if s != "abcde" {
			t.Fatalf("order %s", s)
		}
	}
}

func TestServiceProxy(t *testing.T) {
	var got http.Header
	var target *httptest.Server
	target = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.Header().Set("Location", target.URL+"/login")
		w.WriteHeader(302)
	}))
	defer target.Close()

	// a free port with a free neighbour for the tab
	base := 0
	for p := 20000; p < 30000 && base == 0; p += 7 {
		if ln, err := net.Listen("tcp", "0.0.0.0:"+strconv.Itoa(p+1)); err == nil {
			ln.Close()
			base = p
		}
	}
	setTestConfig(t, func(c *Config) {
		c.Listen = "0.0.0.0:" + strconv.Itoa(base) // phone access
		c.Services = []Service{{ID: "s", Name: "S", URL: target.URL}}
	})
	startServiceProxies()
	defer func() {
		cfgMu.Lock()
		cfg.Services = nil
		cfgMu.Unlock()
		restartServiceProxies()
	}()

	host := "127.0.0.1:" + strconv.Itoa(base+1)
	cl := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	send := func(origin string) *http.Response {
		r, _ := http.NewRequest("POST", "http://"+host+"/x", strings.NewReader("{}"))
		r.Header.Set("Origin", origin)
		r.Header.Set("Referer", origin+"/page")
		r.Header.Set("Cookie", `a="1"; `+sessionCookie+`=secret; b=2`)
		resp, err := cl.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp
	}
	resp := send("http://" + host)
	if loc := resp.Header.Get("Location"); loc != "http://"+host+"/login" {
		t.Errorf("redirect goes to %q", loc)
	}
	if got.Get("Origin") != target.URL || got.Get("Referer") != target.URL+"/page" {
		t.Errorf("origin %q referer %q", got.Get("Origin"), got.Get("Referer"))
	}
	if got.Get("Cookie") != `a="1"; b=2` {
		t.Errorf("cookies %q", got.Get("Cookie"))
	}
	got = nil
	if resp := send("http://evil.example"); resp.StatusCode != 403 || got != nil {
		t.Errorf("foreign site: %d, reached the service: %v", resp.StatusCode, got != nil)
	}
}
