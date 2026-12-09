package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type selfUpdateStatus struct {
	State  string `json:"state"`
	Step   string `json:"step"`
	Error  string `json:"error,omitempty"`
	Target string `json:"target,omitempty"`
}

var selfUpdate struct {
	sync.Mutex
	status selfUpdateStatus
}

// pluginDataDir returns the plugin data folder holding this binary, or an empty string when tokenscope was not installed by the plugin.
func pluginDataDir() string {
	self, err := os.Executable()
	if err != nil {
		return ""
	}
	if p, err := filepath.EvalSymlinks(self); err == nil {
		self = p
	}
	dir := filepath.Dir(self)
	if filepath.Base(dir) != "tokenscope-tokenscope" || filepath.Base(filepath.Dir(dir)) != "data" {
		return ""
	}
	return dir
}

// claudeCommand finds the Claude Code executable on the PATH or in its usual install folder.
func claudeCommand() string {
	if p, err := exec.LookPath("claude"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	for _, p := range []string{filepath.Join(home, ".local", "bin", "claude"), filepath.Join(home, ".local", "bin", "claude.exe"), filepath.Join(home, ".claude", "local", "claude")} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func setSelfUpdate(state, step, errText string) {
	selfUpdate.Lock()
	defer selfUpdate.Unlock()
	selfUpdate.status.State, selfUpdate.status.Step, selfUpdate.status.Error = state, step, errText
}

// handleSelfUpdate starts the update from the dashboard (POST) or reports its progress (GET).
func (s *Server) handleSelfUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		selfUpdate.Lock()
		st := selfUpdate.status
		selfUpdate.Unlock()
		writeJSON(w, st, nil)
		return
	}
	origin := r.Header.Get("Origin")
	if r.Method != http.MethodPost || r.Header.Get("X-Tokenscope-Update") != "1" || (origin != "" && origin != "http://"+r.Host) {
		http.Error(w, "não permitido", http.StatusForbidden)
		return
	}
	data := pluginDataDir()
	if data == "" {
		http.Error(w, "este tokenscope não foi instalado pelo plugin; atualize pelo terminal", http.StatusConflict)
		return
	}
	info := checkUpdate()
	if !info.Available {
		http.Error(w, "já está na versão mais recente", http.StatusConflict)
		return
	}
	selfUpdate.Lock()
	if selfUpdate.status.State == "running" {
		selfUpdate.Unlock()
		writeJSON(w, selfUpdate.status, nil)
		return
	}
	target := strings.TrimPrefix(info.Latest, "v")
	selfUpdate.status = selfUpdateStatus{State: "running", Step: "Atualizando o plugin", Target: target}
	st := selfUpdate.status
	selfUpdate.Unlock()
	go s.runSelfUpdate(data, target)
	writeJSON(w, st, nil)
}

// runSelfUpdate updates the plugin, downloads the matching binary and hands the port over to it.
func (s *Server) runSelfUpdate(data, target string) {
	fail := func(step string, err error) {
		setSelfUpdate("error", step, err.Error())
	}
	claude := claudeCommand()
	if claude == "" {
		fail("Atualizando o plugin", fmt.Errorf("não encontrei o Claude Code (comando claude) nesta máquina; rode os comandos no terminal"))
		return
	}
	for _, args := range [][]string{{"plugin", "marketplace", "update", "tokenscope"}, {"plugin", "update", "tokenscope@tokenscope"}} {
		out, err := runQuiet(2*time.Minute, claude, args...)
		if err != nil {
			fail("Atualizando o plugin", fmt.Errorf("claude %s falhou: %v %s", strings.Join(args, " "), err, lastLine(out)))
			return
		}
	}
	setSelfUpdate("running", "Baixando o tokenscope "+target, "")
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	arch := "amd64"
	if runtime.GOARCH == "arm64" {
		arch = "arm64"
	}
	url := fmt.Sprintf("https://github.com/raylison100/tokenscope/releases/download/v%s/tokenscope_%s_%s%s", target, runtime.GOOS, arch, ext)
	bin := filepath.Join(data, "tokenscope"+ext)
	tmp := filepath.Join(data, ".download-painel")
	if err := download(url, tmp); err != nil {
		os.Remove(tmp)
		fail("Baixando o tokenscope "+target, err)
		return
	}
	os.Remove(bin + ".old")
	if err := os.Rename(bin, bin+".old"); err != nil && !os.IsNotExist(err) {
		os.Remove(tmp)
		fail("Instalando o tokenscope "+target, err)
		return
	}
	if err := os.Rename(tmp, bin); err != nil {
		os.Rename(bin+".old", bin)
		fail("Instalando o tokenscope "+target, err)
		return
	}
	_ = os.WriteFile(filepath.Join(data, "version"), []byte(target), 0o644)
	setSelfUpdate("running", "Reiniciando o serviço", "")
	if err := startDetached(exec.Command(bin, "start", "-addr", s.addr, "-data", s.dataDir)); err != nil {
		fail("Reiniciando o serviço", err)
	}
}

// download saves url to path.
func download(url, path string) error {
	c := http.Client{Timeout: 5 * time.Minute}
	res, err := c.Get(url)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("download de %s respondeu %d", url, res.StatusCode)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, res.Body); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// runQuiet runs a command with a timeout and returns its combined output.
func runQuiet(limit time.Duration, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	hideWindow(cmd)
	done := make(chan struct{})
	var out []byte
	var err error
	go func() {
		out, err = cmd.CombinedOutput()
		close(done)
	}()
	select {
	case <-done:
		return string(out), err
	case <-time.After(limit):
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
		return "", fmt.Errorf("demorou mais de %s", limit)
	}
}

// lastLine returns the last non-empty line of a command output.
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
