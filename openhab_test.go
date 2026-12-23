package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeOH is a small openHAB REST API: things, items, links and one UI page.
type fakeOH struct {
	mu     sync.Mutex
	things map[string]map[string]any
	items  map[string]bool
	links  []string
	meta   map[string]string
	page   map[string]any
	calls  []string
	token  string
	srv    *httptest.Server
}

func newFakeOH(t *testing.T) *fakeOH {
	f := &fakeOH{
		things: map[string]map[string]any{
			"mqtt:broker:mosq": {"UID": "mqtt:broker:mosq", "thingTypeUID": "mqtt:broker"},
		},
		items: map[string]bool{},
		meta:  map[string]string{},
		page: map[string]any{
			"uid": "overview", "component": "oh-layout-page", "config": map[string]any{"label": "Overview"},
			"slots": map[string]any{"default": []any{
				map[string]any{"component": "oh-block", "config": map[string]any{"title": "Old block"},
					"slots": map[string]any{"default": []any{map[string]any{
						"component": "oh-grid-row", "config": map[string]any{},
						"slots": map[string]any{"default": []any{map[string]any{
							"component": "oh-grid-col", "config": map[string]any{"width": "50"},
							"slots": map[string]any{"default": []any{map[string]any{
								"component": "oh-label-card",
								"config":    map[string]any{"item": "Old_item", "title": "Old", "actionAnalyzerItems": []any{"Old_item"}},
							}}},
						}}},
					}}},
				},
			}},
		},
	}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeOH) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	if f.token != "" && r.Header.Get("Authorization") != "Bearer "+f.token {
		w.WriteHeader(401)
		return
	}
	body, _ := io.ReadAll(r.Body)
	p := r.URL.Path
	switch {
	case p == "/rest/":
		json.NewEncoder(w).Encode(map[string]any{"version": "8"})
	case p == "/rest/things" && r.Method == "GET":
		var list []any
		for _, t := range f.things {
			list = append(list, t)
		}
		json.NewEncoder(w).Encode(list)
	case p == "/rest/things" && r.Method == "POST":
		var th map[string]any
		json.Unmarshal(body, &th)
		f.things[th["UID"].(string)] = th
		w.WriteHeader(201)
	case strings.HasPrefix(p, "/rest/things/"):
		uid := strings.TrimPrefix(p, "/rest/things/")
		if r.Method == "PUT" {
			var th map[string]any
			json.Unmarshal(body, &th)
			f.things[uid] = th
			return
		}
		th, ok := f.things[uid]
		if !ok {
			w.WriteHeader(404)
			return
		}
		json.NewEncoder(w).Encode(th)
	case p == "/rest/items":
		var list []map[string]any
		for n := range f.items {
			list = append(list, map[string]any{"name": n, "state": "1.5", "type": "Number"})
		}
		json.NewEncoder(w).Encode(list)
	case strings.HasSuffix(p, "/metadata/stateDescription"):
		f.meta[strings.Split(p, "/")[3]] = string(body)
	case strings.HasPrefix(p, "/rest/items/") && r.Method == "PUT":
		f.items[strings.TrimPrefix(p, "/rest/items/")] = true
	case strings.HasPrefix(p, "/rest/links/"):
		f.links = append(f.links, strings.TrimPrefix(p, "/rest/links/"))
	case p == "/rest/ui/components/ui:page/overview":
		if r.Method == "PUT" {
			var pg map[string]any
			json.Unmarshal(body, &pg)
			f.page = pg
			return
		}
		json.NewEncoder(w).Encode(f.page)
	case strings.HasPrefix(p, "/rest/persistence/items/"):
		var data []map[string]any
		for i := 0; i < 10; i++ {
			st := fmt.Sprintf("%d.5 V", i)
			if i == 3 {
				st = "ON"
			}
			if i == 4 {
				st = "NULL"
			}
			data = append(data, map[string]any{"time": float64(1_700_000_000_000 + int64(9-i)*60_000), "state": st})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	default:
		w.WriteHeader(404)
	}
}

func withOH(t *testing.T, f *fakeOH) {
	setTestConfig(t, func(c *Config) {
		c.OpenHAB.URL = f.srv.URL
		c.OpenHAB.Token = f.token
		c.OpenHAB.Page = "overview"
	})
}

func wizardReq() WizardReq {
	var req WizardReq
	req.Name = "Счётчик"
	req.IP = "192.168.1.34"
	req.AddToPage = true
	req.Values = []WizardValue{
		{Key: "voltage", Title: "Voltage", Unit: "V", Topic: "tele/x/voltage", Group: "main"},
		{Key: "current", Title: "Current", Unit: "A", Topic: "tele/x/current", Group: "main"},
		{Key: "cell1", Title: "Cell 1", Unit: "V", Topic: "tele/x/cell1", Group: "cells"},
		{Key: "cell2", Title: "Cell 2", Unit: "V", Topic: "tele/x/cell2", Group: "cells"},
	}
	req.Combined = []WizardCombined{{Title: "2cells", Item: "voltage", Analyzer: []string{"cell1", "cell2"}}}
	return req
}

func TestBuildPlan(t *testing.T) {
	f := newFakeOH(t)
	f.items["Schetchik_current_1_34"] = true
	withOH(t, f)

	p, err := buildPlan(wizardReq())
	if err != nil {
		t.Fatal(err)
	}
	if p.ThingUID != "mqtt:topic:mosq:1_34" {
		t.Fatalf("thing uid %q", p.ThingUID)
	}
	if len(p.Items) != 4 || p.Items[0].Name != "Schetchik_voltage_1_34" || p.Items[0].Exists || !p.Items[1].Exists {
		t.Fatalf("items %+v", p.Items)
	}
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "Schetchik_current_1_34") {
		t.Fatalf("warnings %v", p.Warnings)
	}
	for _, want := range []string{`title: "Счётчик 192.168.1.34"`, "item: Schetchik_cell1_1_34", `title: "2cells"`, "width: \"25\"", "- Schetchik_cell2_1_34"} {
		if !strings.Contains(p.BlockYAML, want) {
			t.Errorf("block yaml has no %q:\n%s", want, p.BlockYAML)
		}
	}

	// errors the user can fix
	bad := wizardReq()
	bad.Values[1].Key = "voltage"
	if _, err := buildPlan(bad); err == nil {
		t.Error("duplicate value accepted")
	}
	bad = wizardReq()
	bad.Values[0].Topic = " "
	if _, err := buildPlan(bad); err == nil {
		t.Error("empty topic accepted")
	}
	bad = wizardReq()
	bad.Name = "!!!"
	if _, err := buildPlan(bad); err == nil {
		t.Error("name without letters accepted")
	}
	digits := wizardReq()
	digits.Name = "2024"
	if p, err := buildPlan(digits); err != nil || !strings.HasPrefix(p.Items[0].Name, "D2024_") {
		t.Errorf("item name must start with a letter: %v %v", err, p)
	}
}

func TestBuildPlanBrokers(t *testing.T) {
	f := newFakeOH(t)
	f.things["mqtt:broker:second"] = map[string]any{"UID": "mqtt:broker:second", "thingTypeUID": "mqtt:broker"}
	withOH(t, f)
	if _, err := buildPlan(wizardReq()); err == nil || !strings.Contains(err.Error(), "несколько") {
		t.Fatalf("two brokers: %v", err)
	}
	cfgMu.Lock()
	cfg.OpenHAB.BridgeID = "second"
	cfgMu.Unlock()
	p, err := buildPlan(wizardReq())
	if err != nil || p.ThingUID != "mqtt:topic:second:1_34" {
		t.Fatalf("configured broker: %v %v", err, p)
	}
}

func applyWizard(t *testing.T, req WizardReq) map[string]any {
	t.Helper()
	b, _ := json.Marshal(req)
	r := httptest.NewRequest("POST", "/api/wizard/apply", strings.NewReader(string(b)))
	w := httptest.NewRecorder()
	handleWizardApply(w, r)
	var res map[string]any
	json.Unmarshal(w.Body.Bytes(), &res)
	return res
}

func TestWizardApply(t *testing.T) {
	f := newFakeOH(t)
	f.token = "tok"
	withOH(t, f)

	res := applyWizard(t, wizardReq())
	if res["ok"] != true {
		t.Fatalf("apply failed: %v", res)
	}
	th := f.things["mqtt:topic:mosq:1_34"]
	if th == nil || len(th["channels"].([]any)) != 4 {
		t.Fatalf("thing: %v", th)
	}
	if len(f.items) != 4 || len(f.links) != 4 {
		t.Fatalf("items %v links %v", f.items, f.links)
	}
	if !strings.Contains(f.meta["Schetchik_voltage_1_34"], `"%.2f V"`) {
		t.Fatalf("pattern: %v", f.meta)
	}
	blocks := f.page["slots"].(map[string]any)["default"].([]any)
	if len(blocks) != 2 {
		t.Fatalf("page has %d blocks", len(blocks))
	}
	old, _ := json.Marshal(blocks[0])
	if !strings.Contains(string(old), "Old_item") {
		t.Fatal("old block changed")
	}
	backups, _ := filepath.Glob(filepath.Join(baseDir, "backups", "page-overview-*.json"))
	if len(backups) != 1 {
		t.Fatalf("backups: %v", backups)
	}

	// a second run adds nothing new: no duplicate block, no duplicate channels
	res = applyWizard(t, wizardReq())
	if res["ok"] != true {
		t.Fatalf("second apply: %v", res)
	}
	blocks = f.page["slots"].(map[string]any)["default"].([]any)
	if len(blocks) != 2 {
		t.Fatalf("block added twice: %d", len(blocks))
	}
	if n := len(f.things["mqtt:topic:mosq:1_34"]["channels"].([]any)); n != 4 {
		t.Fatalf("channels after second run: %d", n)
	}

	// one more value on an existing thing: only its channel is appended
	more := wizardReq()
	more.Values = append(more.Values, WizardValue{Key: "power", Title: "Power", Unit: "W", Topic: "tele/x/power"})
	applyWizard(t, more)
	if n := len(f.things["mqtt:topic:mosq:1_34"]["channels"].([]any)); n != 5 {
		t.Fatalf("channels after adding power: %d", n)
	}
}

func TestDashboard(t *testing.T) {
	f := newFakeOH(t)
	f.items["Old_item"] = true
	withOH(t, f)
	w := httptest.NewRecorder()
	handleDashboard(w, httptest.NewRequest("GET", "/api/oh/dashboard", nil))
	var res struct {
		Title  string         `json:"title"`
		Blocks []dashBlock    `json:"blocks"`
		Items  map[string]any `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err, w.Body.String())
	}
	if res.Title != "Overview" || len(res.Blocks) != 1 || res.Blocks[0].Cards[0].Item != "Old_item" ||
		res.Blocks[0].Cards[0].Width != "50" || res.Items["Old_item"] == nil {
		t.Fatalf("dashboard: %+v", res)
	}

	// a page with no cards gives [] (the page used to break on null)
	f.page["slots"] = map[string]any{}
	w = httptest.NewRecorder()
	handleDashboard(w, httptest.NewRequest("GET", "/api/oh/dashboard", nil))
	if !strings.Contains(w.Body.String(), `"blocks":[]`) {
		t.Fatalf("empty page: %s", w.Body.String())
	}
}

func TestFetchHistory(t *testing.T) {
	f := newFakeOH(t)
	withOH(t, f)
	d, err := fetchHistory("Any", time.Hour, 400)
	if err != nil {
		t.Fatal(err)
	}
	if len(d) != 9 { // NULL is skipped, ON counts as 1
		t.Fatalf("points: %v", d)
	}
	for i := 1; i < len(d); i++ {
		if d[i][0] < d[i-1][0] {
			t.Fatal("not sorted by time")
		}
	}
	var on bool
	for _, p := range d {
		on = on || p[1] == 1
	}
	if !on {
		t.Fatal("ON not turned into 1")
	}
}

func TestOHStream(t *testing.T) {
	quiet := make(chan struct{})
	var hang bool
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/rest/" {
			mu.Lock()
			h := hang
			mu.Unlock()
			if h {
				w.WriteHeader(503)
				return
			}
			w.Write([]byte("{}"))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		fmt.Fprint(w, "event: message\n")
		fmt.Fprint(w, `data: {"topic":"openhab/items/Temp/statechanged","payload":"{\"type\":\"Decimal\",\"value\":\"21.5\"}","type":"ItemStateChangedEvent"}`+"\n\n")
		fmt.Fprint(w, "data: not json\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-quiet:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(quiet)
	setTestConfig(t, func(c *Config) { c.OpenHAB.URL = srv.URL })

	oldAfter, oldCheck := ohIdleAfter, ohIdleCheck
	ohIdleAfter, ohIdleCheck = 150*time.Millisecond, 50*time.Millisecond
	defer func() { ohIdleAfter, ohIdleCheck = oldAfter, oldCheck }()

	got := make(chan [2]string, 4)
	done := make(chan error, 1)
	go func() {
		done <- ohStream(context.Background(), func(item, state string) { got <- [2]string{item, state} })
	}()
	if v := <-got; v != [2]string{"Temp", "21.5"} {
		t.Fatalf("event: %v", v)
	}

	// quiet but healthy: the stream stays
	select {
	case err := <-done:
		t.Fatalf("stream dropped while openHAB is fine: %v", err)
	case <-time.After(400 * time.Millisecond):
	}

	// openHAB stops answering: the stream is dropped so it can reconnect
	mu.Lock()
	hang = true
	mu.Unlock()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "не отвечает") {
			t.Fatalf("unexpected end: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("hung stream was not dropped")
	}
}

// setTestConfig installs a fresh default config (changed by mod) for one test.
func setTestConfig(t *testing.T, mod func(c *Config)) {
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
	t.Cleanup(func() {
		cfgMu.Lock()
		cfg = old
		cfgMu.Unlock()
	})
}

func TestMain(m *testing.M) {
	// keep test runs from writing smarthub.log or state into the source folder
	baseDir, _ = os.MkdirTemp("", "smarthub-test")
	code := m.Run()
	os.RemoveAll(baseDir)
	os.Exit(code)
}
