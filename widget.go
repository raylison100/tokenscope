package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

const widgetTimeout = 150

// widgetOpen reports whether a widget is already open; when it is not, the service reserves the opening for this caller.
func widgetOpen(addr string) bool {
	c := http.Client{Timeout: time.Second}
	res, err := c.Post("http://"+addr+"/api/widget?claim=1", "text/plain", nil)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	var v struct {
		Open bool `json:"open"`
	}
	return json.NewDecoder(res.Body).Decode(&v) == nil && v.Open
}

// widgetAutoOff reports whether the user turned off opening the widget automatically.
func widgetAutoOff(dataDir string) bool {
	_, err := os.Stat(filepath.Join(dataDir, "widget.off"))
	return err == nil
}

// runWidget opens the floating widget, or turns its automatic opening on or off.
func runWidget(cfg config, action string) error {
	off := filepath.Join(cfg.dataDir, "widget.off")
	switch action {
	case "off", "desligar":
		if err := os.MkdirAll(cfg.dataDir, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(off, nil, 0o644); err != nil {
			return err
		}
		fmt.Println("Abertura automática do widget desligada.")
		return nil
	case "on", "ligar":
		if err := os.Remove(off); err != nil && !os.IsNotExist(err) {
			return err
		}
		fmt.Println("Abertura automática do widget ligada.")
		cfg.ifClosed = true
	case "":
	default:
		return fmt.Errorf("use widget, widget on ou widget off")
	}
	if cfg.ifClosed && widgetAutoOff(cfg.dataDir) {
		return nil
	}
	if err := runStart(cfg); err != nil {
		return err
	}
	if widgetOpen(cfg.addr) {
		if !cfg.ifClosed {
			fmt.Println("O widget já está aberto.")
		}
		return nil
	}
	url := "http://" + cfg.addr + "/widget.html"
	appURL := url + "?app=1"
	if runtime.GOOS == "linux" && !isWSL() {
		appURL = url + "?launch=1"
	}
	if b := findBrowser(); b != "" {
		if err := startDetached(exec.Command(b, widgetArgs(cfg.dataDir, appURL)...)); err == nil {
			return nil
		}
	}
	return openBrowser(url)
}

// widgetArgs returns the browser arguments for the widget app window; on Linux it gets its own profile so the window size is honored.
func widgetArgs(dataDir, url string) []string {
	args := []string{"--app=" + url, "--window-size=300,190"}
	if runtime.GOOS == "linux" && !isWSL() {
		args = append(args[:1], "--window-size=320,430", "--user-data-dir="+filepath.Join(dataDir, "widget-browser"), "--no-first-run", "--no-default-browser-check", "--disable-popup-blocking", "--class=tokenscope")
	}
	return args
}

// findBrowser returns the path of an installed Chromium-based browser that supports app windows.
func findBrowser() string {
	var paths []string
	switch {
	case runtime.GOOS == "windows":
		for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA")} {
			if base != "" {
				paths = append(paths, filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"),
					filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"))
			}
		}
	case runtime.GOOS == "darwin":
		paths = []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser"}
	case isWSL():
		paths = []string{"/mnt/c/Program Files/Google/Chrome/Application/chrome.exe",
			"/mnt/c/Program Files (x86)/Google/Chrome/Application/chrome.exe",
			"/mnt/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe",
			"/mnt/c/Program Files/Microsoft/Edge/Application/msedge.exe"}
	default:
		for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"} {
			if p, err := exec.LookPath(name); err == nil {
				return p
			}
		}
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
