//go:build !windows

package main

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestDataDir(t *testing.T) {
	conf := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", conf)
	t.Setenv("APPIMAGE", "")
	portable := t.TempDir()
	installed := filepath.Join(conf, "smarthub")
	if got := dataDir(portable); got != portable {
		t.Errorf("unpacked archive: %s", got)
	}
	if got := dataDir("/usr/bin"); got != installed {
		t.Errorf("package: %s", got)
	}
	if st, err := os.Stat(installed); err != nil || st.Mode().Perm() != 0700 {
		t.Errorf("data folder: %v %v", st, err)
	}
	t.Setenv("APPIMAGE", "/home/me/SmartHub.AppImage")
	if got := dataDir(portable); got != installed {
		t.Errorf("AppImage: %s", got)
	}
}

func TestStarted(t *testing.T) {
	if !started(exec.Command("true")) {
		t.Error("a command that succeeds")
	}
	if started(exec.Command("false")) || started(exec.Command("no-such-browser")) {
		t.Error("a command that fails must not count as an open window")
	}
}

func TestReverseProxyIsNotThisPC(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/config", nil)
	r.RemoteAddr = "127.0.0.1:5000"
	if !isLoopback(r) {
		t.Fatal("this PC must be trusted")
	}
	r.Header.Set("X-Forwarded-For", "203.0.113.7")
	if isLoopback(r) {
		t.Error("a visitor behind a local reverse proxy must log in")
	}
}

func TestSecondLaunchKeepsLog(t *testing.T) {
	old := baseDir
	baseDir = t.TempDir()
	defer func() { baseDir = old }()
	p := filepath.Join(baseDir, "smarthub.log")
	os.WriteFile(p, []byte("first\n"), 0644)
	openLog(false)
	if b, _ := os.ReadFile(p); string(b) != "first\n" {
		t.Errorf("log of the running program was wiped: %q", b)
	}
	openLog(true)
	if b, _ := os.ReadFile(p); len(b) != 0 {
		t.Errorf("a new run starts a new log: %q", b)
	}
}
