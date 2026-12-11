package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Service is an external web UI shown as a tab inside SmartHub.
type Service struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
	Icon string `json:"icon"`
}

type Config struct {
	Listen string `json:"listen"` // address of the local UI server, e.g. 127.0.0.1:8787

	OpenInBrowser bool `json:"openInBrowser"` // use Edge/Chrome instead of the built-in window

	OpenHAB struct {
		URL      string `json:"url"`
		Token    string `json:"token"`
		Page     string `json:"page"`     // UI page that new blocks are appended to
		BridgeID string `json:"bridgeId"` // id of the MQTT broker Thing (mqtt:broker:<id>), empty = detect
	} `json:"openhab"`

	NodeRED struct {
		URL      string `json:"url"`
		FlowID   string `json:"flowId"`
		BrokerID string `json:"brokerId"` // id of the mqtt-broker config node, empty = detect
	} `json:"nodered"`

	MQTT struct {
		Host     string `json:"host"`
		Port     int    `json:"port"`
		User     string `json:"user"`
		Password string `json:"password"`
		// Topics to subscribe to, e.g. "tele/#", "stat/#". Empty means everything ("#").
		Topics []string `json:"topics,omitempty"`
	} `json:"mqtt"`

	Discovery struct {
		Subnets  []string `json:"subnets"` // e.g. "192.168.1"
		From     int      `json:"from"`    // first host octet to scan
		To       int      `json:"to"`      // last host octet to scan
		Port     int      `json:"port"`
		TopicTpl string   `json:"topicTpl"` // default Tasmota topic, {id} = 249_34
	} `json:"discovery"`

	Services []Service `json:"services"`

	// Access from other devices in the network ("phone access").
	Access struct {
		PasswordHash string   `json:"passwordHash,omitempty"` // pbkdf2, never sent to the page
		Hosts        []string `json:"hosts,omitempty"`        // extra names SmartHub may be opened by, e.g. smarthub.home

		// only in requests from the settings page, never stored
		Password      string `json:"password,omitempty"`
		ClearPassword bool   `json:"clearPassword,omitempty"`
	} `json:"access"`
}

// public is the config as the page sees it: stored secrets are replaced by a mask.
func (c Config) public() Config {
	if c.OpenHAB.Token != "" {
		c.OpenHAB.Token = secretMask
	}
	if c.MQTT.Password != "" {
		c.MQTT.Password = secretMask
	}
	c.Access.PasswordHash = ""
	c.Access.Password = ""
	c.Access.ClearPassword = false
	return c
}

// mergeSecrets fills in what the page could not know: masked secrets keep their
// stored value, and the password is hashed (or cleared) on request.
// It reports whether the access password changed.
func (c *Config) mergeSecrets(old Config) bool {
	if c.OpenHAB.Token == secretMask {
		c.OpenHAB.Token = old.OpenHAB.Token
	}
	if c.MQTT.Password == secretMask {
		c.MQTT.Password = old.MQTT.Password
	}
	changed := false
	switch {
	case c.Access.ClearPassword:
		c.Access.PasswordHash = ""
		changed = old.Access.PasswordHash != ""
	case c.Access.Password != "":
		c.Access.PasswordHash = hashPassword(c.Access.Password)
		changed = true
	default:
		c.Access.PasswordHash = old.Access.PasswordHash
	}
	c.Access.Password = ""
	c.Access.ClearPassword = false
	return changed
}

func defaultConfig() *Config {
	c := &Config{Listen: "127.0.0.1:8787"}
	c.OpenHAB.URL = "http://192.168.1.10:8080"
	c.OpenHAB.Page = "overview"
	c.NodeRED.URL = "http://192.168.1.10:1880"
	c.MQTT.Host = "192.168.1.10"
	c.MQTT.Port = 1883
	c.Discovery.Subnets = []string{"192.168.1"}
	c.Discovery.From = 6
	c.Discovery.To = 248
	c.Discovery.Port = 80
	c.Discovery.TopicTpl = "tele/tasmota_{id}/SENSOR"
	c.Services = []Service{
		{ID: "openhab", Name: "openHAB", URL: "http://192.168.1.10:8080", Icon: "home"},
		{ID: "nodered", Name: "Node-RED", URL: "http://192.168.1.10:1880", Icon: "flow"},
	}
	return c
}

var (
	cfgMu   sync.RWMutex
	cfg     *Config
	baseDir string // folder of the exe: config, backups and state live next to it
)

func cfgPath() string { return filepath.Join(baseDir, "smarthub.config.json") }

func loadConfig() error {
	c := defaultConfig()
	b, err := os.ReadFile(cfgPath())
	if err == nil {
		if err := json.Unmarshal(b, c); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	cfgMu.Lock()
	cfg = c
	cfgMu.Unlock()
	return saveConfig(c)
}

func saveConfig(c *Config) error {
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(cfgPath(), b, 0600)
}

func getCfg() Config {
	cfgMu.RLock()
	defer cfgMu.RUnlock()
	return *cfg
}

func setCfg(c *Config) error {
	cfgMu.Lock()
	cfg = c
	cfgMu.Unlock()
	return saveConfig(c)
}

// state files (discovery lists etc.) next to the exe
func readState(name string, v any) {
	b, err := os.ReadFile(filepath.Join(baseDir, name))
	if err == nil {
		_ = json.Unmarshal(b, v)
	}
}

func writeState(name string, v any) error {
	b, _ := json.MarshalIndent(v, "", "  ")
	return os.WriteFile(filepath.Join(baseDir, name), b, 0600)
}
