package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

func nrDo(method, path string, body any, out any) error {
	c := getCfg()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, strings.TrimRight(c.NodeRED.URL, "/")+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := httpc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("Node-RED %s %s: %d %s", method, path, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	if out != nil && len(b) > 0 {
		return json.Unmarshal(b, out)
	}
	return nil
}

type nrNode struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Label  string `json:"label"`
	Name   string `json:"name"`
	Broker string `json:"broker"`
	Port   any    `json:"port"`
	Z      string `json:"z"`
}

func handleNRFlows(w http.ResponseWriter, r *http.Request) {
	var all []nrNode
	if err := nrDo("GET", "/flows", nil, &all); err != nil {
		writeErr(w, 502, err)
		return
	}
	var flows, brokers []map[string]any
	for _, n := range all {
		switch n.Type {
		case "tab":
			flows = append(flows, map[string]any{"id": n.ID, "label": n.Label})
		case "mqtt-broker":
			brokers = append(brokers, map[string]any{"id": n.ID, "name": n.Name, "broker": n.Broker, "port": n.Port})
		}
	}
	writeJSON(w, map[string]any{"flows": flows, "brokers": brokers})
}

// brokerID returns the configured mqtt-broker node or finds the one pointing at our broker.
func brokerID() (string, error) {
	c := getCfg()
	var all []nrNode
	if err := nrDo("GET", "/flows", nil, &all); err != nil {
		return "", err
	}
	var first, ours string
	for _, n := range all {
		if n.Type != "mqtt-broker" {
			continue
		}
		if n.ID == c.NodeRED.BrokerID {
			return n.ID, nil
		}
		if first == "" {
			first = n.ID
		}
		// "192.168.1.1" must not match a broker at "192.168.1.10"
		if ours == "" && strings.EqualFold(brokerHost(n.Broker), c.MQTT.Host) {
			ours = n.ID
		}
	}
	if ours != "" {
		return ours, nil
	}
	if first == "" {
		return "", fmt.Errorf("в Node-RED нет ни одного MQTT-брокера")
	}
	return first, nil
}

// brokerHost: Node-RED keeps either a bare host or a URL such as mqtt://host:1883.
func brokerHost(s string) string {
	if u, err := url.Parse(s); err == nil && u.Host != "" {
		return u.Hostname()
	}
	return strings.TrimSpace(s)
}

const nrFunc = `// SmartHub: splits the device JSON into one topic per value
let p = msg.payload;
if (typeof p === "string") { try { p = JSON.parse(p); } catch (e) { return null; } }
const map = %s;
const get = (o, path) => path.split(".").reduce((a, k) => (a == null ? undefined : a[k]), o);
const out = [];
for (const topic in map) {
    const v = get(p, map[topic]);
    if (v !== undefined && v !== null && v !== "") out.push({ topic: topic, payload: v });
}
return [out];`

func nodeRedAddDevice(req WizardReq) (string, error) {
	c := getCfg()
	mapping := omap{}
	for _, v := range req.Values {
		if v.JSONPath != "" {
			mapping = append(mapping, kv{strings.TrimSpace(v.Topic), v.JSONPath})
		}
	}
	if len(mapping) == 0 {
		return "нечего добавлять: не указаны поля JSON", nil
	}
	if strings.TrimSpace(req.NodeRED.SourceTopic) == "" {
		return "", fmt.Errorf("не указан топик с JSON от устройства")
	}
	broker, err := brokerID()
	if err != nil {
		return "", err
	}
	flowID := firstNonEmpty(req.NodeRED.FlowID, c.NodeRED.FlowID)
	if flowID == "" {
		return "", fmt.Errorf("не выбран поток Node-RED: выберите его в мастере или в настройках")
	}
	comment := "--- " + req.Name + " " + req.IP + " (SmartHub) ---"
	if flowID == "new" {
		// a second run must not create the same flow again
		var all []nrNode
		if err := nrDo("GET", "/flows", nil, &all); err != nil {
			return "", err
		}
		for _, n := range all {
			if n.Type == "comment" && n.Name == comment {
				return "устройство уже есть в потоке " + n.Z + ", пропускаю", nil
			}
		}
		var res struct {
			ID string `json:"id"`
		}
		label := firstNonEmpty(req.NodeRED.NewLabel, req.Name)
		if err := nrDo("POST", "/flow", map[string]any{"label": label, "nodes": []any{}, "configs": []any{}}, &res); err != nil {
			return "", err
		}
		flowID = res.ID
	}

	var flow map[string]json.RawMessage
	if err := nrDo("GET", "/flow/"+url.PathEscape(flowID), nil, &flow); err != nil {
		return "", err
	}
	var nodes []json.RawMessage
	if n, ok := flow["nodes"]; ok {
		if err := json.Unmarshal(n, &nodes); err != nil { // saving now would wipe the flow
			return "", fmt.Errorf("поток %s: %v", flowID, err)
		}
	}
	maxY := 0.0
	for _, raw := range nodes {
		var n struct {
			Type string  `json:"type"`
			Name string  `json:"name"`
			Y    float64 `json:"y"`
		}
		_ = json.Unmarshal(raw, &n)
		if n.Y > maxY {
			maxY = n.Y
		}
		if n.Type == "comment" && n.Name == comment {
			return "устройство уже есть в потоке " + flowID + ", пропускаю", nil
		}
	}

	mj, _ := json.MarshalIndent(mapping, "", "    ")
	y := maxY + 100
	if len(nodes) == 0 {
		y = 60
	}
	idIn, idFn, idOut, idCm := randID()+randID(), randID()+randID(), randID()+randID(), randID()+randID()
	add := []any{
		omap{{"id", idCm}, {"type", "comment"}, {"z", flowID}, {"name", comment}, {"info", ""}, {"x", 260}, {"y", y}, {"wires", []any{}}},
		omap{{"id", idIn}, {"type", "mqtt in"}, {"z", flowID}, {"name", "In " + req.Name}, {"topic", strings.TrimSpace(req.NodeRED.SourceTopic)},
			{"qos", "0"}, {"datatype", "auto-detect"}, {"broker", broker}, {"nl", false}, {"rap", true}, {"rh", 0},
			{"inputs", 0}, {"x", 200}, {"y", y + 50}, {"wires", []any{[]any{idFn}}}},
		omap{{"id", idFn}, {"type", "function"}, {"z", flowID}, {"name", "split " + req.Name}, {"func", fmt.Sprintf(nrFunc, mj)},
			{"outputs", 1}, {"timeout", 0}, {"noerr", 0}, {"initialize", ""}, {"finalize", ""}, {"libs", []any{}},
			{"x", 450}, {"y", y + 50}, {"wires", []any{[]any{idOut}}}},
		omap{{"id", idOut}, {"type", "mqtt out"}, {"z", flowID}, {"name", "Out " + req.Name}, {"topic", ""},
			{"qos", ""}, {"retain", ""}, {"respTopic", ""}, {"contentType", ""}, {"userProps", ""}, {"correl", ""},
			{"expiry", ""}, {"broker", broker}, {"x", 700}, {"y", y + 50}, {"wires", []any{}}},
	}
	for _, n := range add {
		b, _ := json.Marshal(n)
		nodes = append(nodes, b)
	}
	flow["nodes"], _ = json.Marshal(nodes)
	if _, ok := flow["id"]; !ok {
		flow["id"], _ = json.Marshal(flowID)
	}
	if err := nrDo("PUT", "/flow/"+url.PathEscape(flowID), flow, nil); err != nil {
		return "", err
	}
	return fmt.Sprintf("в поток %s добавлено 4 узла, %d значений", flowID, len(mapping)), nil
}
