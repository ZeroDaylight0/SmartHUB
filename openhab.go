package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var ohOnline atomic.Bool

var httpc = &http.Client{Timeout: 20 * time.Second}

// ohDo calls the openHAB REST API with the API token.
func ohDo(method, path string, body any, ctype string) (*http.Response, error) {
	c := getCfg()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	case []byte:
		rd = bytes.NewReader(b)
		if ctype == "" {
			ctype = "application/json"
		}
	default:
		j, _ := json.Marshal(b)
		rd = bytes.NewReader(j)
		ctype = "application/json"
	}
	req, err := http.NewRequest(method, strings.TrimRight(c.OpenHAB.URL, "/")+path, rd)
	if err != nil {
		return nil, err
	}
	if c.OpenHAB.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.OpenHAB.Token)
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	req.Header.Set("Accept", "application/json")
	return httpc.Do(req)
}

// ohJSON performs a request and decodes a JSON answer; non-2xx is an error.
func ohJSON(method, path string, body any, out any) error {
	resp, err := ohDo(method, path, body, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("openHAB %s %s: %d %s", method, path, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	if out != nil && len(b) > 0 {
		return json.Unmarshal(b, out)
	}
	return nil
}

// ---------- live item states via openHAB SSE ----------

// ohStreamCancel stops the current event stream, so a new address or token
// from the settings is used right away instead of after the old stream breaks.
var (
	ohStreamMu     sync.Mutex
	ohStreamCancel context.CancelFunc
	ohRestart      = make(chan struct{}, 1)
)

func restartOHStream() {
	ohStreamMu.Lock()
	if ohStreamCancel != nil {
		ohStreamCancel()
	}
	ohStreamMu.Unlock()
	select {
	case ohRestart <- struct{}{}:
	default:
	}
}

func ohEventLoop() {
	pending := map[string]string{}
	var mu sync.Mutex
	go func() {
		for range time.Tick(300 * time.Millisecond) {
			mu.Lock()
			if len(pending) > 0 {
				events.publish("st", pending)
				pending = map[string]string{}
			}
			mu.Unlock()
		}
	}()
	lastErr := ""
	for {
		ctx, cancel := context.WithCancel(context.Background())
		ohStreamMu.Lock()
		ohStreamCancel = cancel
		ohStreamMu.Unlock()
		err := ohStream(ctx, func(item, state string) {
			mu.Lock()
			pending[item] = state
			mu.Unlock()
		})
		cancel()
		wasOnline := ohOnline.Swap(false)
		events.publish("oh", false)
		// once per problem, not every 5 seconds: a server may be away for days
		if wasOnline || err.Error() != lastErr {
			log.Printf("openHAB events: %v, reconnecting", err)
			lastErr = err.Error()
		}
		select {
		case <-time.After(5 * time.Second):
		case <-ohRestart: // settings changed: reconnect at once
		}
	}
}

func ohStream(ctx context.Context, fn func(item, state string)) error {
	c := getCfg()
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(c.OpenHAB.URL, "/")+
		"/rest/events?topics=openhab/items/*/statechanged", nil)
	if err != nil {
		return err
	}
	if c.OpenHAB.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.OpenHAB.Token)
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := sseClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	ohOnline.Store(true)
	events.publish("oh", true)

	// Watchdog: a server that hangs (or a network that silently drops the
	// connection) would leave this stream waiting forever with stale values on
	// screen. After a quiet spell, ask openHAB directly; if it does not answer,
	// drop the stream and reconnect.
	var lastData atomic.Int64
	lastData.Store(time.Now().UnixNano())
	stale := make(chan struct{})
	watchCtx, stopWatch := context.WithCancel(ctx)
	defer stopWatch()
	go func() {
		t := time.NewTicker(ohIdleCheck)
		defer t.Stop()
		for {
			select {
			case <-watchCtx.Done():
				return
			case <-t.C:
				if time.Since(time.Unix(0, lastData.Load())) < ohIdleAfter {
					continue
				}
				if ohPing(watchCtx) == nil {
					lastData.Store(time.Now().UnixNano()) // just quiet, the server is fine
					continue
				}
				close(stale)
				resp.Body.Close() // unblocks the reader below
				return
			}
		}
	}()

	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 4<<20)
	for sc.Scan() {
		lastData.Store(time.Now().UnixNano())
		line := sc.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		var ev struct {
			Topic   string `json:"topic"`
			Payload string `json:"payload"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(line[5:])), &ev) != nil {
			continue
		}
		parts := strings.Split(ev.Topic, "/")
		if len(parts) < 4 {
			continue
		}
		var p struct {
			Value string `json:"value"`
		}
		_ = json.Unmarshal([]byte(ev.Payload), &p)
		fn(parts[2], p.Value)
	}
	select {
	case <-stale:
		return fmt.Errorf("openHAB не отвечает %s, переподключаюсь", ohIdleAfter)
	default:
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return io.EOF
}

// how long the event stream may stay silent before openHAB is checked
var (
	ohIdleAfter = 90 * time.Second
	ohIdleCheck = 15 * time.Second
)

// sseClient has no overall timeout (the stream is endless) but does not wait
// forever for a server that accepted the connection and never answers.
var sseClient = &http.Client{Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	ResponseHeaderTimeout: 20 * time.Second,
}}

// ohPing checks that openHAB answers at all.
func ohPing(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	c := getCfg()
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(c.OpenHAB.URL, "/")+"/rest/", nil)
	if err != nil {
		return err
	}
	if c.OpenHAB.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.OpenHAB.Token)
	}
	resp, err := httpc.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 500 {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}

// ---------- dashboard ----------

type dashCard struct {
	Title    string   `json:"title"`
	Item     string   `json:"item"`
	Trend    string   `json:"trend,omitempty"`
	Footer   string   `json:"footer,omitempty"`
	Analyzer []string `json:"analyzer,omitempty"`
	Width    string   `json:"width,omitempty"`
}

type dashBlock struct {
	Title string     `json:"title"`
	Cards []dashCard `json:"cards"`
}

type comp struct {
	Component string            `json:"component"`
	Config    map[string]any    `json:"config"`
	Slots     map[string][]comp `json:"slots"`
}

func str(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return ""
}

func strList(v any) []string {
	var out []string
	if arr, ok := v.([]any); ok {
		for _, x := range arr {
			if s := str(x); s != "" {
				out = append(out, s)
			}
		}
	} else if s := str(v); s != "" {
		out = []string{s}
	}
	return out
}

// collectCards walks a component tree and returns every card that shows an item.
func collectCards(c comp, width string, out *[]dashCard) {
	if c.Component == "oh-grid-col" {
		if w := str(c.Config["width"]); w != "" {
			width = w
		}
	}
	if item := str(c.Config["item"]); item != "" && strings.HasSuffix(c.Component, "-card") {
		card := dashCard{
			Title:    str(c.Config["title"]),
			Item:     item,
			Trend:    str(c.Config["trendItem"]),
			Footer:   str(c.Config["footer"]),
			Analyzer: strList(c.Config["actionAnalyzerItems"]),
			Width:    width,
		}
		*out = append(*out, card)
	}
	// a fixed slot order, or the cards would change places on every load
	names := make([]string, 0, len(c.Slots))
	for n := range c.Slots {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		for _, ch := range c.Slots[n] {
			collectCards(ch, width, out)
		}
	}
}

type ohItem struct {
	Name             string `json:"name"`
	Label            string `json:"label"`
	State            string `json:"state"`
	Type             string `json:"type"`
	StateDescription *struct {
		Pattern string `json:"pattern"`
	} `json:"stateDescription,omitempty"`
}

func handleDashboard(w http.ResponseWriter, r *http.Request) {
	c := getCfg()
	page := r.URL.Query().Get("page")
	if page == "" {
		page = c.OpenHAB.Page
	}
	var pg comp
	if err := ohJSON("GET", "/rest/ui/components/ui:page/"+url.PathEscape(page), nil, &pg); err != nil {
		writeErr(w, 502, err)
		return
	}
	var items []ohItem
	if err := ohJSON("GET", "/rest/items?recursive=false&fields=name,label,state,type,stateDescription", nil, &items); err != nil {
		writeErr(w, 502, err)
		return
	}
	blocks := []dashBlock{} // an empty page is [] in JSON, not null
	for _, b := range pg.Slots["default"] {
		var cards []dashCard
		collectCards(b, "", &cards)
		if len(cards) == 0 {
			continue
		}
		blocks = append(blocks, dashBlock{Title: str(b.Config["title"]), Cards: cards})
	}
	type itemOut struct {
		Label   string `json:"l"`
		State   string `json:"s"`
		Type    string `json:"t"`
		Pattern string `json:"p,omitempty"`
	}
	im := make(map[string]itemOut, len(items))
	for _, it := range items {
		o := itemOut{Label: it.Label, State: it.State, Type: it.Type}
		if it.StateDescription != nil {
			o.Pattern = it.StateDescription.Pattern
		}
		im[it.Name] = o
	}
	writeJSON(w, map[string]any{"page": page, "title": str(pg.Config["label"]), "blocks": blocks, "items": im})
}

// ---------- history (persistence), downsampled and cached ----------

type histEntry struct {
	at   time.Time
	data [][2]float64
}

var (
	histMu    sync.Mutex
	histCache = map[string]histEntry{}
)

var ranges = map[string]time.Duration{
	"1h": time.Hour, "6h": 6 * time.Hour, "12h": 12 * time.Hour, "24h": 24 * time.Hour,
	"3d": 72 * time.Hour, "7d": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour, "365d": 365 * 24 * time.Hour,
}

func handleHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	dur, ok := ranges[q.Get("range")]
	if !ok {
		dur = 24 * time.Hour
	}
	points, _ := strconv.Atoi(q.Get("points"))
	if points <= 0 || points > 2000 {
		points = 400
	}
	ttl := 60 * time.Second
	if dur <= 6*time.Hour {
		ttl = 15 * time.Second
	}
	out := map[string]any{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4) // be gentle with the openHAB server
	for _, item := range strings.Split(q.Get("items"), ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		wg.Add(1)
		go func(item string) {
			defer wg.Done()
			key := fmt.Sprintf("%s|%s|%d", item, q.Get("range"), points)
			histMu.Lock()
			e, ok := histCache[key]
			histMu.Unlock()
			if !ok || time.Since(e.at) > ttl {
				sem <- struct{}{}
				pruneHistCache()
				data, err := fetchHistory(item, dur, points)
				<-sem
				if err != nil {
					mu.Lock()
					out[item] = map[string]string{"error": err.Error()}
					mu.Unlock()
					return
				}
				e = histEntry{at: time.Now(), data: data}
				histMu.Lock()
				histCache[key] = e
				histMu.Unlock()
			}
			mu.Lock()
			out[item] = e.data
			mu.Unlock()
		}(item)
	}
	wg.Wait()
	writeJSON(w, out)
}

// pruneHistCache drops entries nobody asked for in a while, so the cache does
// not grow for as long as the program runs.
func pruneHistCache() {
	histMu.Lock()
	defer histMu.Unlock()
	for k, e := range histCache {
		if time.Since(e.at) > 10*time.Minute {
			delete(histCache, k)
		}
	}
}

// clearHistCache forgets everything, e.g. when another openHAB server is set.
func clearHistCache() {
	histMu.Lock()
	histCache = map[string]histEntry{}
	histMu.Unlock()
}

func fetchHistory(item string, dur time.Duration, points int) ([][2]float64, error) {
	end := time.Now().UTC()
	start := end.Add(-dur)
	const f = "2006-01-02T15:04:05.000Z07:00"
	path := fmt.Sprintf("/rest/persistence/items/%s?starttime=%s&endtime=%s",
		url.PathEscape(item), url.QueryEscape(start.Format(f)), url.QueryEscape(end.Format(f)))
	var res struct {
		Data []struct {
			Time  float64 `json:"time"`
			State string  `json:"state"`
		} `json:"data"`
	}
	if err := ohJSON("GET", path, nil, &res); err != nil {
		return nil, err
	}
	raw := make([][2]float64, 0, len(res.Data))
	for _, d := range res.Data {
		s := strings.Fields(d.State)
		if len(s) == 0 {
			continue
		}
		v, ok := parseNum(s[0])
		if !ok {
			switch s[0] {
			case "ON", "OPEN":
				v = 1
			case "OFF", "CLOSED":
				v = 0
			default:
				continue
			}
		}
		raw = append(raw, [2]float64{d.Time / 1000, v})
	}
	sort.Slice(raw, func(i, j int) bool { return raw[i][0] < raw[j][0] })
	return downsample(raw, points), nil
}

// downsample keeps the min and max of each bucket so spikes stay visible.
func downsample(d [][2]float64, points int) [][2]float64 {
	if len(d) <= points || points < 4 {
		return d
	}
	buckets := points / 2
	t0, t1 := d[0][0], d[len(d)-1][0]
	span := (t1 - t0) / float64(buckets)
	if span <= 0 {
		return d[len(d)-points:]
	}
	out := make([][2]float64, 0, points+2)
	i := 0
	for b := 0; b < buckets && i < len(d); b++ {
		end := t0 + span*float64(b+1)
		minI, maxI := -1, -1
		for ; i < len(d) && (d[i][0] <= end || b == buckets-1); i++ {
			if minI < 0 || d[i][1] < d[minI][1] {
				minI = i
			}
			if maxI < 0 || d[i][1] > d[maxI][1] {
				maxI = i
			}
		}
		if minI < 0 {
			continue
		}
		if minI == maxI {
			out = append(out, d[minI])
		} else if minI < maxI {
			out = append(out, d[minI], d[maxI])
		} else {
			out = append(out, d[maxI], d[minI])
		}
	}
	return out
}

func handleCommand(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Item    string `json:"item"`
		Command string `json:"command"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err)
		return
	}
	if strings.TrimSpace(req.Item) == "" {
		writeErr(w, 400, fmt.Errorf("не указан item"))
		return
	}
	resp, err := ohDo("POST", "/rest/items/"+url.PathEscape(req.Item), req.Command, "text/plain")
	if err != nil {
		writeErr(w, 502, err)
		return
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		writeErr(w, 502, fmt.Errorf("openHAB: %d %s", resp.StatusCode, strings.TrimSpace(string(b))))
		return
	}
	writeJSON(w, map[string]any{"status": resp.StatusCode})
}

func handlePersistence(w http.ResponseWriter, r *http.Request) {
	var list []map[string]any
	if err := ohJSON("GET", "/rest/persistence", nil, &list); err != nil {
		writeErr(w, 502, err)
		return
	}
	writeJSON(w, list)
}
