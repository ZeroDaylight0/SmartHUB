//go:build windows

package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
)

func init() {
	runtime.LockOSThread() // the window must live on the main thread
	// crisp rendering on high-DPI screens (per-monitor v2)
	if p := syscall.NewLazyDLL("user32.dll").NewProc("SetProcessDpiAwarenessContext"); p.Find() == nil {
		p.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = -4
	}
}

// openWindow shows SmartHub in its own native window (WebView2, built into
// Windows 10/11). Closing the window quits the program.
func openWindow(url string) {
	if getCfg().OpenInBrowser {
		browserMode(url)
		return
	}
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:  filepath.Join(os.Getenv("LocalAppData"), "SmartHub", "webview"),
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title: "SmartHub", Width: 1440, Height: 900, Center: true,
		},
	})
	if w == nil {
		log.Printf("WebView2 is not available, falling back to the browser")
		browserMode(url)
		return
	}
	defer w.Destroy()
	w.SetSize(900, 600, webview2.HintMin)
	darkTitleBar(uintptr(w.Window()))
	w.Navigate(url)
	w.Run()
	os.Exit(0)
}

// darkTitleBar paints the native title bar in the app's colours (Windows 10 20H1+ / 11).
func darkTitleBar(hwnd uintptr) {
	dwm := syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	if dwm.Find() != nil || hwnd == 0 {
		return
	}
	set := func(attr uintptr, v uint32) { dwm.Call(hwnd, attr, uintptr(unsafe.Pointer(&v)), 4) }
	set(20, 1)          // DWMWA_USE_IMMERSIVE_DARK_MODE
	set(19, 1)          // same flag on older Windows 10 builds
	set(35, 0x0013090E) // DWMWA_CAPTION_COLOR  #0e0913 (BGR)
	set(36, 0x00F5EAEE) // DWMWA_TEXT_COLOR     #eeeaf5
	set(34, 0x00291B1F) // DWMWA_BORDER_COLOR   #1f1b29
}

// dataDir: SmartHub.exe is portable, its files always live next to it.
func dataDir(exeDir string) string { return exeDir }

func openBrowser(url string) {
	candidates := []string{
		os.Getenv("ProgramFiles(x86)") + `\Microsoft\Edge\Application\msedge.exe`,
		os.Getenv("ProgramFiles") + `\Microsoft\Edge\Application\msedge.exe`,
		os.Getenv("ProgramFiles") + `\Google\Chrome\Application\chrome.exe`,
		os.Getenv("ProgramFiles(x86)") + `\Google\Chrome\Application\chrome.exe`,
		os.Getenv("LocalAppData") + `\Google\Chrome\Application\chrome.exe`,
	}
	profile := filepath.Join(os.Getenv("LocalAppData"), "SmartHub", "browser")
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			err := exec.Command(p, "--app="+url, "--user-data-dir="+profile,
				"--window-size=1440,900", "--no-first-run", "--disable-features=Translate").Start()
			if err == nil {
				return
			}
		}
	}
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// browserMode: open the UI in Edge/Chrome and exit once no window is left.
func browserMode(url string) {
	openBrowser(url)
	idleWatchdog()
}
