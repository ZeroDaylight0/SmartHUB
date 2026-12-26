package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"math"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

const (
	maxPayload = 64 * 1024
	histLen    = 300
	previewLen = 160
)

type topicState struct {
	Payload  []byte
	Retained bool
	QoS      byte
	Count    int
	Last     time.Time
	Hist     []histPoint // numeric payload history
	Prev     []byte      // previous payload, for the diff view
}

type histPoint struct {
	T float64 `json:"t"`
	V float64 `json:"v"`
}

var (
	mqMu       sync.RWMutex
	mqTopics   = map[string]*topicState{}
	mqDirty    = map[string]struct{}{}
	mqClient   mqtt.Client // guarded by mqClientMu: settings can replace it at any time
	mqClientMu sync.RWMutex
	mqRate     int // messages during the last second
	mqCount    int
)

func randID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func startMQTT() {
	c := getCfg()
	opts := mqtt.NewClientOptions()
	opts.AddBroker("tcp://" + net.JoinHostPort(strings.Trim(c.MQTT.Host, "[] "), strconv.Itoa(c.MQTT.Port))) // IPv6 needs brackets
	opts.SetClientID("smarthub-" + randID())
	if c.MQTT.User != "" {
		opts.SetUsername(c.MQTT.User)
		opts.SetPassword(c.MQTT.Password)
	}
	opts.SetAutoReconnect(true)
	opts.SetConnectRetry(true)
	opts.SetConnectRetryInterval(5 * time.Second)
	opts.SetMaxReconnectInterval(15 * time.Second)
	opts.SetOrderMatters(true) // otherwise an older value can overwrite a newer one
	opts.SetOnConnectHandler(func(cl mqtt.Client) {
		log.Printf("MQTT connected")
		events.publish("mq", true)
		filters := map[string]byte{}
		for _, t := range subscribeTopics(c.MQTT.Topics) {
			filters[t] = 0
		}
		if tok := cl.SubscribeMultiple(filters, onMessage); tok.WaitTimeout(5*time.Second) && tok.Error() != nil {
			log.Printf("MQTT subscribe: %v", tok.Error())
		}
	})
	opts.SetConnectionLostHandler(func(cl mqtt.Client, err error) {
		log.Printf("MQTT lost: %v", err)
		events.publish("mq", false)
	})
	cl := mqtt.NewClient(opts)
	mqClientMu.Lock()
	mqClient = cl
	mqClientMu.Unlock()
	cl.Connect()
}

// subscribeTopics cleans the list from the settings; empty means every topic.
func subscribeTopics(list []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range list {
		t = strings.TrimSpace(t)
		if t == "" || seen[t] {
			continue
		}
		if t == "#" {
			return []string{"#"}
		}
		seen[t] = true
		out = append(out, t)
	}
	if len(out) == 0 {
		return []string{"#"}
	}
	return out
}

func client() mqtt.Client {
	mqClientMu.RLock()
	defer mqClientMu.RUnlock()
	return mqClient
}

func restartMQTT() {
	if cl := client(); cl != nil {
		cl.Disconnect(200)
		events.publish("mq", false) // a requested disconnect is not reported by the client
	}
	mqMu.Lock()
	mqTopics = map[string]*topicState{}
	mqDirty = map[string]struct{}{}
	mqMu.Unlock()
	startMQTT()
}

func mqttConnected() bool {
	cl := client()
	return cl != nil && cl.IsConnectionOpen()
}

func init() {
	// push changed topics to the browser in small batches
	go func() {
		tick := time.NewTicker(250 * time.Millisecond)
		sec := time.NewTicker(time.Second)
		for {
			select {
			case <-sec.C:
				mqMu.Lock()
				stopped := mqRate > 0 && mqCount == 0
				mqRate, mqCount = mqCount, 0
				mqMu.Unlock()
				if stopped { // no more topic batches to carry the rate
					events.publish("mqtt", map[string]any{"u": []topicSummary{}, "rate": 0})
				}
			case <-tick.C:
				mqMu.Lock()
				if len(mqDirty) == 0 {
					mqMu.Unlock()
					continue
				}
				batch := make([]topicSummary, 0, len(mqDirty))
				for t := range mqDirty {
					batch = append(batch, summarize(t, mqTopics[t]))
				}
				mqDirty = map[string]struct{}{}
				rate := mqRate
				mqMu.Unlock()
				events.publish("mqtt", map[string]any{"u": batch, "rate": rate})
			}
		}
	}()
}

func onMessage(_ mqtt.Client, m mqtt.Message) {
	p := m.Payload()
	if len(p) > maxPayload {
		p = p[:maxPayload]
	}
	now := time.Now()
	mqMu.Lock()
	defer mqMu.Unlock()
	mqCount++
	t := m.Topic()
	st := mqTopics[t]
	if st == nil {
		st = &topicState{}
		mqTopics[t] = st
	}
	if len(p) == 0 {
		// empty message = cleared retained message: drop the topic
		delete(mqTopics, t)
		mqDirty[t] = struct{}{}
		return
	}
	st.Prev = st.Payload
	st.Payload = append([]byte(nil), p...)
	// Live messages never carry the retain flag, but the broker still keeps the
	// retained one: it is gone only after an empty message.
	st.Retained = st.Retained || m.Retained()
	st.QoS = m.Qos()
	st.Count++
	st.Last = now
	if v, ok := parseNum(strings.TrimSpace(string(p))); ok {
		st.Hist = append(st.Hist, histPoint{float64(now.UnixMilli()) / 1000, v})
		if len(st.Hist) > histLen {
			st.Hist = st.Hist[len(st.Hist)-histLen:]
		}
	}
	mqDirty[t] = struct{}{}
}

// parseNum reads a finite number. Sensors do send "nan" and "inf", which
// ParseFloat accepts but JSON cannot carry.
func parseNum(s string) (float64, bool) {
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
}

type topicSummary struct {
	T  string `json:"t"`
	P  string `json:"p"`
	R  bool   `json:"r,omitempty"`
	N  int    `json:"n"`
	TS int64  `json:"ts"`
	D  bool   `json:"d,omitempty"` // deleted
}

func summarize(t string, st *topicState) topicSummary {
	if st == nil {
		return topicSummary{T: t, D: true}
	}
	return topicSummary{T: t, P: cutUTF8(string(st.Payload), previewLen), R: st.Retained, N: st.Count, TS: st.Last.UnixMilli()}
}

// cutUTF8 shortens s to at most n bytes without splitting a character in two
// (a half character turns into "\ufffd" in JSON, e.g. in Cyrillic payloads).
func cutUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// validTopic reports whether t can be published to: not empty, no wildcards.
func validTopic(t string) bool {
	return t != "" && !strings.ContainsAny(t, "#+\x00")
}

func handleTopics(w http.ResponseWriter, r *http.Request) {
	mqMu.RLock()
	out := make([]topicSummary, 0, len(mqTopics))
	for t, st := range mqTopics {
		out = append(out, summarize(t, st))
	}
	rate := mqRate
	mqMu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].T < out[j].T })
	writeJSON(w, map[string]any{"topics": out, "rate": rate, "connected": mqttConnected()})
}

func handleTopic(w http.ResponseWriter, r *http.Request) {
	t := r.URL.Query().Get("t")
	mqMu.RLock()
	st := mqTopics[t]
	var res map[string]any
	if st != nil {
		res = map[string]any{
			"t": t, "p": string(st.Payload), "prev": string(st.Prev), "r": st.Retained, "q": st.QoS,
			"n": st.Count, "ts": st.Last.UnixMilli(), "hist": append([]histPoint(nil), st.Hist...),
		}
	}
	mqMu.RUnlock()
	if res == nil {
		writeJSON(w, map[string]any{"t": t, "missing": true})
		return
	}
	writeJSON(w, res)
}

func handlePublish(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Topic   string `json:"topic"`
		Payload string `json:"payload"`
		QoS     byte   `json:"qos"`
		Retain  bool   `json:"retain"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err)
		return
	}
	if !validTopic(req.Topic) {
		writeErr(w, 400, fmt.Errorf("неверный топик: в нём не должно быть # и +"))
		return
	}
	if req.QoS > 2 {
		writeErr(w, 400, fmt.Errorf("QoS может быть 0, 1 или 2"))
		return
	}
	if !mqttConnected() {
		writeErr(w, 502, fmt.Errorf("нет связи с MQTT-брокером"))
		return
	}
	tok := client().Publish(req.Topic, req.QoS, req.Retain, req.Payload)
	if !tok.WaitTimeout(5 * time.Second) {
		writeErr(w, 502, fmt.Errorf("брокер не ответил за 5 секунд"))
		return
	}
	if err := tok.Error(); err != nil {
		writeErr(w, 502, fmt.Errorf("не удалось отправить: %v", err))
		return
	}
	if req.Retain {
		markRetained(req.Topic)
	}
	writeJSON(w, map[string]any{"ok": true})
}

// handleClearRetained removes retained messages for a topic or a whole subtree.
func handleClearRetained(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Topic   string `json:"topic"`
		Subtree bool   `json:"subtree"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err)
		return
	}
	if !validTopic(req.Topic) {
		writeErr(w, 400, fmt.Errorf("неверный топик"))
		return
	}
	if !mqttConnected() {
		writeErr(w, 502, fmt.Errorf("нет связи с MQTT-брокером"))
		return
	}
	mqMu.RLock()
	var list []string
	list = append(list, req.Topic) // an empty retained message is harmless if nothing was retained
	for t := range mqTopics {
		if t == req.Topic {
			continue
		}
		if req.Subtree && strings.HasPrefix(t, req.Topic+"/") {
			list = append(list, t)
		}
	}
	mqMu.RUnlock()
	cleared := 0
	for _, t := range list {
		tok := client().Publish(t, 0, true, []byte{})
		if tok.WaitTimeout(3*time.Second) && tok.Error() == nil {
			cleared++
		}
	}
	writeJSON(w, map[string]any{"cleared": cleared})
}

// lastPayload is used by the wizard to look at what a device actually sends.
func lastPayload(t string) (string, bool) {
	mqMu.RLock()
	defer mqMu.RUnlock()
	if st := mqTopics[t]; st != nil {
		return string(st.Payload), true
	}
	return "", false
}

// topicsWithPrefix lists known topics starting with prefix.
func topicsWithPrefix(prefix string) []string {
	mqMu.RLock()
	defer mqMu.RUnlock()
	var out []string
	for t := range mqTopics {
		if strings.HasPrefix(t, prefix) {
			out = append(out, t)
		}
	}
	sort.Strings(out)
	return out
}

// markRetained remembers that we published a retained message ourselves: the
// broker echoes it to us as a live message without the retain flag.
func markRetained(t string) {
	go func() {
		time.Sleep(300 * time.Millisecond)
		mqMu.Lock()
		if st := mqTopics[t]; st != nil {
			st.Retained = true
			mqDirty[t] = struct{}{}
		}
		mqMu.Unlock()
	}()
}
