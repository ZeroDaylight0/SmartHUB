package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestNodeRedAddDevice(t *testing.T) {
	var mu sync.Mutex
	flow := map[string]any{"id": "f1", "label": "Devices", "nodes": []any{
		map[string]any{"id": "n1", "type": "inject", "y": 120.0},
	}}
	all := []any{
		map[string]any{"id": "f1", "type": "tab", "label": "Devices"},
		map[string]any{"id": "b1", "type": "mqtt-broker", "name": "other", "broker": "10.0.0.9"},
		map[string]any{"id": "b2", "type": "mqtt-broker", "name": "mosq", "broker": "192.168.1.10"},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.Method + " " + r.URL.Path {
		case "GET /flows":
			json.NewEncoder(w).Encode(all)
		case "GET /flow/f1":
			json.NewEncoder(w).Encode(flow)
		case "PUT /flow/f1":
			b, _ := io.ReadAll(r.Body)
			flow = map[string]any{}
			json.Unmarshal(b, &flow)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	setTestConfig(t, func(c *Config) { c.NodeRED.URL = srv.URL })

	req := wizardReq()
	req.NodeRED.Enabled = true
	req.NodeRED.FlowID = "f1"
	req.NodeRED.SourceTopic = "tele/tasmota_1_34/SENSOR"
	req.Values[0].JSONPath = "ENERGY.Voltage"
	req.Values[1].JSONPath = "ENERGY.Current"

	msg, err := nodeRedAddDevice(req)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "4 узла, 2 значений") {
		t.Fatalf("message: %s", msg)
	}
	nodes := flow["nodes"].([]any)
	if len(nodes) != 5 {
		t.Fatalf("nodes: %d", len(nodes))
	}
	var fn, in map[string]any
	for _, n := range nodes {
		m := n.(map[string]any)
		switch m["type"] {
		case "function":
			fn = m
		case "mqtt in":
			in = m
		}
	}
	if in["broker"] != "b2" || in["topic"] != "tele/tasmota_1_34/SENSOR" || in["y"].(float64) != 270 {
		t.Fatalf("mqtt in: %v", in)
	}
	if !strings.Contains(fn["func"].(string), `"tele/x/voltage": "ENERGY.Voltage"`) {
		t.Fatalf("function: %s", fn["func"])
	}

	// the same device again: skipped, flow unchanged
	msg, err = nodeRedAddDevice(req)
	if err != nil || !strings.Contains(msg, "уже есть") || len(flow["nodes"].([]any)) != 5 {
		t.Fatalf("second run: %v %s %d", err, msg, len(flow["nodes"].([]any)))
	}

	// no flow chosen anywhere: a clear error instead of a broken request
	req.NodeRED.FlowID = ""
	if _, err := nodeRedAddDevice(req); err == nil {
		t.Fatal("missing flow accepted")
	}
}
