package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// WizardValue is one measured value of a device (voltage, cell 3, PV power...).
type WizardValue struct {
	Key      string `json:"key"`      // voltage, cell1, pv_power
	Title    string `json:"title"`    // card title: Voltage
	Unit     string `json:"unit"`     // V
	Topic    string `json:"topic"`    // state topic openHAB listens to
	JSONPath string `json:"jsonPath"` // where Node-RED finds it in the device JSON, e.g. ENERGY.Voltage
	Group    string `json:"group"`    // main | solar | cells | bms
}

type WizardCombined struct {
	Title    string   `json:"title"`
	Item     string   `json:"item"`     // value key shown on the card
	Analyzer []string `json:"analyzer"` // value keys drawn together on the chart
}

type WizardReq struct {
	Name       string           `json:"name"`
	IP         string           `json:"ip"`
	DeviceID   string           `json:"deviceId"` // 249_34
	ThingLabel string           `json:"thingLabel"`
	Values     []WizardValue    `json:"values"`
	Combined   []WizardCombined `json:"combined"`
	AddToPage  bool             `json:"addToPage"`
	NodeRED    struct {
		Enabled     bool   `json:"enabled"`
		FlowID      string `json:"flowId"` // "" = config default, "new" = create
		NewLabel    string `json:"newLabel"`
		SourceTopic string `json:"sourceTopic"`
	} `json:"nodered"`
}

type planItem struct {
	Name    string `json:"name"`
	Label   string `json:"label"`
	Unit    string `json:"unit"`
	Channel string `json:"channel"`
	Topic   string `json:"topic"`
	Exists  bool   `json:"exists"`
}

type wizardPlan struct {
	ThingUID    string     `json:"thingUid"`
	ThingLabel  string     `json:"thingLabel"`
	ThingExists bool       `json:"thingExists"`
	Items       []planItem `json:"items"`
	BlockTitle  string     `json:"blockTitle"`
	BlockExists bool       `json:"blockExists"`
	BlockYAML   string     `json:"blockYaml"`
	NodeRED     string     `json:"nodered"`
	Warnings    []string   `json:"warnings"`

	block  omap
	thing  omap
	values []WizardValue
}

var translit = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "e", 'ж': "zh", 'з': "z", 'и': "i",
	'й': "y", 'к': "k", 'л': "l", 'м': "m", 'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t",
	'у': "u", 'ф': "f", 'х': "h", 'ц': "c", 'ч': "ch", 'ш': "sh", 'щ': "sch", 'ъ': "", 'ы': "y", 'ь': "",
	'э': "e", 'ю': "yu", 'я': "ya", 'і': "i", 'ї': "yi", 'є': "ye", 'ґ': "g",
}

var (
	nonIdent   = regexp.MustCompile(`[^A-Za-z0-9_]+`)
	underscore = regexp.MustCompile(`_+`)
)

// ident turns any text into a valid openHAB name part.
func ident(s string) string {
	var b strings.Builder
	for _, r := range s {
		lr := []rune(strings.ToLower(string(r)))[0]
		if t, ok := translit[lr]; ok {
			if lr != r && t != "" { // keep capital letters
				t = strings.ToUpper(t[:1]) + t[1:]
			}
			b.WriteString(t)
		} else {
			b.WriteRune(r)
		}
	}
	out := strings.Trim(nonIdent.ReplaceAllString(b.String(), "_"), "_")
	return underscore.ReplaceAllString(out, "_")
}

// DeviceID: 192.168.1.34 -> 1_34
func deviceIDFromIP(ip string) string {
	p := strings.Split(strings.TrimSpace(ip), ".")
	if len(p) == 4 {
		return p[2] + "_" + p[3]
	}
	return ident(ip)
}

func unitPattern(unit string) string {
	switch unit {
	case "":
		return "%.2f"
	case "%":
		return "%.2f %%"
	}
	return "%.2f " + unit
}

func categoryFor(key string) string {
	switch {
	case strings.Contains(key, "temp"):
		return "Temperature"
	case strings.Contains(key, "hum"):
		return "Humidity"
	case strings.HasPrefix(key, "pv_"):
		return "SolarPlant"
	case strings.Contains(key, "soc"):
		return "Battery"
	}
	return "Energy"
}

func buildPlan(req WizardReq) (*wizardPlan, error) {
	c := getCfg()
	req.Name = strings.TrimSpace(req.Name)
	req.IP = strings.TrimSpace(req.IP)
	if req.Name == "" || req.IP == "" {
		return nil, fmt.Errorf("укажите имя устройства и IP")
	}
	if len(req.Values) == 0 {
		return nil, fmt.Errorf("отметьте хотя бы одну величину")
	}
	if req.DeviceID == "" {
		req.DeviceID = deviceIDFromIP(req.IP)
	}
	req.DeviceID = ident(req.DeviceID)
	nameID := ident(req.Name)
	if nameID == "" {
		return nil, fmt.Errorf("имя устройства должно содержать буквы или цифры")
	}
	if nameID[0] >= '0' && nameID[0] <= '9' {
		nameID = "D" + nameID // openHAB item names must start with a letter
	}
	if req.DeviceID == "" {
		return nil, fmt.Errorf("не удалось составить ID устройства: укажите его вручную")
	}
	// found out now, not after half of the device has been created
	if req.NodeRED.Enabled {
		if firstNonEmpty(req.NodeRED.FlowID, c.NodeRED.FlowID) == "" {
			return nil, fmt.Errorf("не выбран поток Node-RED: выберите его в мастере или в настройках")
		}
		if strings.TrimSpace(req.NodeRED.SourceTopic) == "" {
			return nil, fmt.Errorf("не указан топик с JSON от устройства")
		}
	}
	if req.ThingLabel == "" {
		req.ThingLabel = req.Name + " " + req.IP
	}

	bridge, err := bridgeID()
	if err != nil {
		return nil, err
	}
	c.OpenHAB.BridgeID = bridge
	p := &wizardPlan{
		ThingUID:   fmt.Sprintf("mqtt:topic:%s:%s", c.OpenHAB.BridgeID, req.DeviceID),
		ThingLabel: req.ThingLabel,
		BlockTitle: req.Name + " " + req.IP,
	}

	// existing things/items, so nothing is overwritten
	var th map[string]any
	existingCh := map[string]bool{}
	if err := ohJSON("GET", "/rest/things/"+url.PathEscape(p.ThingUID), nil, &th); err == nil {
		p.ThingExists = true
		if chs, ok := th["channels"].([]any); ok {
			for _, ch := range chs {
				if m, ok := ch.(map[string]any); ok {
					existingCh[str(m["id"])] = true
				}
			}
		}
	}
	var items []struct {
		Name string `json:"name"`
	}
	if err := ohJSON("GET", "/rest/items?recursive=false&fields=name", nil, &items); err != nil {
		return nil, fmt.Errorf("нет связи с openHAB: %v", err)
	}
	have := map[string]bool{}
	for _, it := range items {
		have[it.Name] = true
	}

	seen := map[string]bool{}
	itemOf := map[string]string{}
	var channels []any
	for i := range req.Values {
		v := &req.Values[i]
		v.Key = ident(strings.ToLower(v.Key))
		if v.Key == "" || seen[v.Key] {
			return nil, fmt.Errorf("повторяющаяся или пустая величина: %q", v.Key)
		}
		seen[v.Key] = true
		if strings.TrimSpace(v.Topic) == "" {
			return nil, fmt.Errorf("не указан топик для %s", v.Title)
		}
		name := fmt.Sprintf("%s_%s_%s", nameID, v.Key, req.DeviceID)
		chID := fmt.Sprintf("%s_%s", req.DeviceID, v.Key)
		itemOf[v.Key] = name
		p.Items = append(p.Items, planItem{
			Name: name, Label: req.Name + " " + v.Title, Unit: v.Unit,
			Channel: p.ThingUID + ":" + chID, Topic: v.Topic, Exists: have[name],
		})
		if have[name] {
			p.Warnings = append(p.Warnings, "Item "+name+" уже есть: оставлю его как есть и только привяжу к каналу")
		}
		if existingCh[chID] {
			p.Warnings = append(p.Warnings, "Канал "+chID+" уже есть в Thing: не трогаю его")
			continue
		}
		chConf := omap{{"formatBeforePublish", "%.2f"}, {"stateTopic", strings.TrimSpace(v.Topic)}}
		if v.Unit != "" {
			chConf = append(chConf, kv{"unit", v.Unit})
		}
		channels = append(channels, omap{
			{"uid", p.ThingUID + ":" + chID}, {"id", chID}, {"channelTypeUID", "mqtt:number"},
			{"itemType", "Number"}, {"kind", "STATE"}, {"label", chID}, {"description", ""},
			{"defaultTags", []any{}}, {"properties", omap{}}, {"configuration", chConf},
		})
	}
	p.values = req.Values
	p.thing = omap{
		{"UID", p.ThingUID}, {"label", req.ThingLabel}, {"thingTypeUID", "mqtt:topic"},
		{"bridgeUID", "mqtt:broker:" + c.OpenHAB.BridgeID}, {"configuration", omap{}},
		{"properties", omap{}}, {"channels", channels},
	}

	// --- page block ---
	card := func(title, item, unit string, analyzer []string, width string) omap {
		an := make([]any, len(analyzer))
		for i, a := range analyzer {
			an[i] = a
		}
		cc := omap{
			{"action", "analyzer"}, {"actionAnalyzerCoordSystem", "time"}, {"actionAnalyzerItems", an},
			{"footer", unit}, {"item", item}, {"title", title}, {"trendItem", item},
		}
		return omap{
			{"component", "oh-grid-col"}, {"config", omap{{"width", width}}},
			{"slots", omap{{"default", []any{omap{{"component", "oh-label-card"}, {"config", cc}}}}}},
		}
	}
	var rows []any
	addRow := func(cols []any) {
		if len(cols) > 0 {
			rows = append(rows, omap{{"component", "oh-grid-row"}, {"config", omap{}}, {"slots", omap{{"default", cols}}}})
		}
	}
	for _, group := range []string{"main", "bms", "solar", "cells"} {
		var vs []WizardValue
		for _, v := range req.Values {
			g := v.Group
			if g == "" {
				g = "main"
			}
			if g == group {
				vs = append(vs, v)
			}
		}
		var cols []any
		for i, v := range vs {
			w := "50"
			if group == "cells" {
				w = "25"
			} else if i == len(vs)-1 && len(vs)%2 == 1 && len(vs) > 1 {
				w = "100"
			}
			cols = append(cols, card(v.Title, itemOf[v.Key], v.Unit, []string{itemOf[v.Key]}, w))
		}
		if group == "cells" {
			for _, cb := range req.Combined {
				item := itemOf[ident(strings.ToLower(cb.Item))]
				var an []string
				unit := ""
				for _, k := range cb.Analyzer {
					if n := itemOf[ident(strings.ToLower(k))]; n != "" {
						an = append(an, n)
					}
				}
				for _, v := range req.Values {
					if v.Key == ident(strings.ToLower(cb.Item)) {
						unit = v.Unit
					}
				}
				if item != "" && len(an) > 0 {
					cols = append(cols, card(cb.Title, item, unit, an, "100"))
				}
			}
		}
		addRow(cols)
	}
	p.block = omap{{"component", "oh-block"}, {"config", omap{{"title", p.BlockTitle}}}, {"slots", omap{{"default", rows}}}}
	var y strings.Builder
	toYAML([]any{p.block}, 1, &y)
	p.BlockYAML = y.String()

	if req.AddToPage {
		if pg, err := getPageRaw(c.OpenHAB.Page); err == nil {
			for _, b := range pg.blocks {
				var bb struct {
					Config map[string]any `json:"config"`
				}
				_ = json.Unmarshal(b, &bb)
				if str(bb.Config["title"]) == p.BlockTitle {
					p.BlockExists = true
					p.Warnings = append(p.Warnings, "На странице уже есть блок «"+p.BlockTitle+"»: новый добавлять не буду")
				}
			}
		} else {
			p.Warnings = append(p.Warnings, "Не удалось прочитать страницу "+c.OpenHAB.Page+": "+err.Error())
		}
	}

	if req.NodeRED.Enabled {
		n := 0
		for _, v := range req.Values {
			if v.JSONPath != "" {
				n++
			}
		}
		target := "поток " + firstNonEmpty(req.NodeRED.FlowID, c.NodeRED.FlowID)
		if req.NodeRED.FlowID == "new" {
			target = "новый поток «" + firstNonEmpty(req.NodeRED.NewLabel, req.Name) + "»"
		}
		p.NodeRED = fmt.Sprintf("%s: слушаю %s, разбираю JSON и публикую %d значений в отдельные топики", target, req.NodeRED.SourceTopic, n)
		if n == 0 {
			p.Warnings = append(p.Warnings, "Node-RED включён, но ни у одной величины не указано поле JSON")
		}
	}
	return p, nil
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

func handleWizardPlan(w http.ResponseWriter, r *http.Request) {
	var req WizardReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err)
		return
	}
	p, err := buildPlan(req)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, p)
}

type step struct {
	Name string `json:"name"`
	OK   bool   `json:"ok"`
	Msg  string `json:"msg,omitempty"`
}

func handleWizardApply(w http.ResponseWriter, r *http.Request) {
	var req WizardReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err)
		return
	}
	p, err := buildPlan(req)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	c := getCfg()
	var steps []step
	add := func(name string, err error, msg string) bool {
		s := step{Name: name, OK: err == nil, Msg: msg}
		if err != nil {
			s.Msg = err.Error()
		}
		steps = append(steps, s)
		return err == nil
	}

	// 1. Node-RED: split the device JSON into one topic per value
	if req.NodeRED.Enabled {
		msg, err := nodeRedAddDevice(req)
		add("Node-RED", err, msg)
	}

	// 2. Thing with channels (existing channels are kept untouched)
	if err := ensureThing(p); !add("Thing "+p.ThingUID, err, "") {
		writeJSON(w, map[string]any{"steps": steps, "ok": false})
		return
	}

	// 3. Items, display pattern and links
	for _, it := range p.Items {
		if !it.Exists {
			body := omap{{"type", "Number"}, {"name", it.Name}, {"label", it.Label},
				{"category", categoryFor(strings.ToLower(it.Name))}, {"tags", []any{"Point"}}, {"groupNames", []any{}}}
			err := ohJSON("PUT", "/rest/items/"+url.PathEscape(it.Name), body, nil)
			if !add("Item "+it.Name, err, "") {
				continue
			}
			meta := omap{{"value", " "}, {"config", omap{{"pattern", unitPattern(it.Unit)}}}}
			err = ohJSON("PUT", "/rest/items/"+url.PathEscape(it.Name)+"/metadata/stateDescription", meta, nil)
			if err != nil {
				add("Формат "+it.Name, err, "")
			}
		}
		link := omap{{"itemName", it.Name}, {"channelUID", it.Channel}, {"configuration", omap{}}}
		err := ohJSON("PUT", "/rest/links/"+url.PathEscape(it.Name)+"/"+url.PathEscape(it.Channel), link, nil)
		add("Связь "+it.Name, err, "")
	}

	// 4. Block at the end of the page
	if req.AddToPage && !p.BlockExists {
		backup, err := appendBlock(c.OpenHAB.Page, p.block)
		add("Блок «"+p.BlockTitle+"» на странице "+c.OpenHAB.Page, err, "бэкап: "+backup)
	}

	ok := true
	for _, s := range steps {
		ok = ok && s.OK
	}
	writeJSON(w, map[string]any{"steps": steps, "ok": ok})
}

func ensureThing(p *wizardPlan) error {
	if !p.ThingExists {
		return ohJSON("POST", "/rest/things", p.thing, nil)
	}
	var th map[string]any
	if err := ohJSON("GET", "/rest/things/"+url.PathEscape(p.ThingUID), nil, &th); err != nil {
		return err
	}
	var newCh []any
	for _, e := range p.thing {
		if e.K == "channels" {
			newCh, _ = e.V.([]any)
		}
	}
	if len(newCh) == 0 {
		return nil
	}
	chs, _ := th["channels"].([]any)
	th["channels"] = append(chs, newCh...)
	for _, k := range []string{"statusInfo", "editable", "firmwareStatus", "actions"} {
		delete(th, k)
	}
	if th["configuration"] == nil {
		th["configuration"] = map[string]any{}
	}
	if th["properties"] == nil {
		th["properties"] = map[string]any{}
	}
	return ohJSON("PUT", "/rest/things/"+url.PathEscape(p.ThingUID), th, nil)
}

// ---------- page editing: existing blocks stay byte-for-byte as they are ----------

type rawPage struct {
	top    map[string]json.RawMessage
	slots  map[string]json.RawMessage
	blocks []json.RawMessage
	raw    []byte
}

func getPageRaw(page string) (*rawPage, error) {
	resp, err := ohDo("GET", "/rest/ui/components/ui:page/"+url.PathEscape(page), nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("страница %s: %v", page, err)
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("страница %s: %d %s", page, resp.StatusCode, string(b))
	}
	p := &rawPage{raw: b}
	if err := json.Unmarshal(b, &p.top); err != nil {
		return nil, err
	}
	if s, ok := p.top["slots"]; ok && string(s) != "null" {
		if err := json.Unmarshal(s, &p.slots); err != nil {
			return nil, err
		}
	}
	if p.slots == nil {
		p.slots = map[string]json.RawMessage{}
	}
	if d, ok := p.slots["default"]; ok && string(d) != "null" {
		if err := json.Unmarshal(d, &p.blocks); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func appendBlock(page string, block omap) (string, error) {
	p, err := getPageRaw(page)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(baseDir, "backups")
	_ = os.MkdirAll(dir, 0755)
	backup := filepath.Join(dir, fmt.Sprintf("page-%s-%s.json", ident(page), time.Now().Format("2006-01-02_15-04-05")))
	if err := os.WriteFile(backup, p.raw, 0644); err != nil {
		return "", fmt.Errorf("не удалось сохранить бэкап: %v", err)
	}
	nb, _ := json.Marshal(block)
	p.blocks = append(p.blocks, nb)
	p.slots["default"], _ = json.Marshal(p.blocks)
	p.top["slots"], _ = json.Marshal(p.slots)
	body, _ := json.Marshal(p.top)
	if err := ohJSON("PUT", "/rest/ui/components/ui:page/"+url.PathEscape(page), body, nil); err != nil {
		return backup, err
	}
	return backup, nil
}

// bridgeID returns the configured MQTT broker Thing id or finds the only one in openHAB.
func bridgeID() (string, error) {
	// the full UID, as openHAB shows it, is fine too
	if id := strings.TrimPrefix(strings.TrimSpace(getCfg().OpenHAB.BridgeID), "mqtt:broker:"); id != "" {
		return id, nil
	}
	var things []struct {
		UID          string `json:"UID"`
		ThingTypeUID string `json:"thingTypeUID"`
	}
	if err := ohJSON("GET", "/rest/things", nil, &things); err != nil {
		return "", fmt.Errorf("нет связи с openHAB: %v", err)
	}
	var found []string
	for _, t := range things {
		if t.ThingTypeUID == "mqtt:broker" {
			found = append(found, strings.TrimPrefix(t.UID, "mqtt:broker:"))
		}
	}
	switch len(found) {
	case 0:
		return "", fmt.Errorf("в openHAB нет MQTT-брокера (Thing mqtt:broker)")
	case 1:
		return found[0], nil
	}
	return "", fmt.Errorf("в openHAB несколько MQTT-брокеров (%s): укажите нужный в настройках", strings.Join(found, ", "))
}
