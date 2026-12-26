//go:build !windows

package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// openWindow shows SmartHub in a window of an installed browser and quits once
// the window is closed. Without a screen (a server, a Raspberry Pi over SSH) or
// without a browser it keeps running, and other devices use it over the network.
func openWindow(url string) {
	if hasDisplay() && openBrowser(url) {
		idleWatchdog()
		return
	}
	log.Printf("no browser to open here: SmartHub keeps running on %s, press Ctrl+C to stop it", url)
	select {}
}

func hasDisplay() bool {
	return runtime.GOOS == "darwin" || os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}

// openBrowser prefers a Chromium-based browser: --app gives a window of its own,
// without tabs and an address bar. Everything else opens as an ordinary tab.
func openBrowser(url string) bool {
	if !getCfg().OpenInBrowser {
		for _, b := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser",
			"microsoft-edge", "microsoft-edge-stable", "brave-browser", "vivaldi"} {
			if p, err := exec.LookPath(b); err == nil && started(exec.Command(p, "--app="+url, "--window-size=1440,900", "--disable-features=Translate")) {
				return true
			}
		}
	}
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	return started(exec.Command(opener, url))
}

// started runs a command and reports whether it works: still running after a few
// seconds, or finished without an error (Chrome refuses to run as root, and
// xdg-open fails when there is no browser).
func started(cmd *exec.Cmd) bool {
	if err := cmd.Start(); err != nil {
		return false
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			log.Printf("%s: %v", filepath.Base(cmd.Path), err)
		}
		return err == nil
	case <-time.After(3 * time.Second):
		return true
	}
}

// dataDir picks the folder for the settings, the log and the backups. An unpacked
// archive is portable, like the exe: they live next to the program. Installed from
// a package or run as an AppImage, SmartHub uses ~/.config/smarthub.
func dataDir(exeDir string) string {
	if os.Getenv("APPIMAGE") == "" && !systemDir(exeDir) && writable(exeDir) {
		return exeDir
	}
	conf, err := os.UserConfigDir()
	if err != nil {
		return exeDir
	}
	d := filepath.Join(conf, "smarthub")
	if err := os.MkdirAll(d, 0700); err != nil {
		log.Printf("data folder: %v", err)
	}
	return d
}

// systemDir: folders that belong to the system, writable or not (root may write to /usr/bin).
func systemDir(dir string) bool {
	for _, p := range []string{"/usr", "/bin", "/sbin", "/nix", "/snap"} {
		if dir == p || strings.HasPrefix(dir, p+"/") {
			return true
		}
	}
	return false
}

func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".smarthub-*.tmp")
	if err != nil {
		return false
	}
	f.Close()
	os.Remove(f.Name())
	return true
}
