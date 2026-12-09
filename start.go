package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// alive reports whether a tokenscope service answers at addr.
func alive(addr string, timeout time.Duration) bool {
	c := http.Client{Timeout: timeout}
	res, err := c.Get("http://" + addr + "/api/filters")
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}

// runStart starts the service in the background when nothing answers at the configured address.
func runStart(cfg config) error {
	if alive(cfg.addr, time.Second) {
		if version == "dev" || serviceVersion(cfg.addr) == version || !quitService(cfg.addr) {
			return nil
		}
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if err := startDetached(exec.Command(self, "serve", "-addr", cfg.addr, "-data", cfg.dataDir)); err != nil {
		return fmt.Errorf("não consegui iniciar o serviço: %w", err)
	}
	for i := 0; i < 20; i++ {
		if alive(cfg.addr, 500*time.Millisecond) {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("o serviço não respondeu em %s", cfg.addr)
}

// serviceVersion returns the version of the service at addr, or an empty string when it does not say.
func serviceVersion(addr string) string {
	c := http.Client{Timeout: time.Second}
	res, err := c.Get("http://" + addr + "/api/version")
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	var v struct {
		Version string `json:"version"`
	}
	if json.NewDecoder(res.Body).Decode(&v) != nil {
		return ""
	}
	return v.Version
}

// quitService asks the service at addr to quit and reports whether it stopped answering.
func quitService(addr string) bool {
	req, err := http.NewRequest(http.MethodPost, "http://"+addr+"/api/quit", nil)
	if err != nil {
		return false
	}
	req.Header.Set("X-Tokenscope-Quit", "1")
	c := http.Client{Timeout: time.Second}
	res, err := c.Do(req)
	if err != nil {
		return false
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return false
	}
	for i := 0; i < 20; i++ {
		time.Sleep(250 * time.Millisecond)
		if !alive(addr, 300*time.Millisecond) {
			return true
		}
	}
	return false
}

type statusInput struct {
	Cost struct {
		TotalCostUSD float64 `json:"total_cost_usd"`
	} `json:"cost"`
	ContextWindow struct {
		UsedPercentage *float64 `json:"used_percentage"`
	} `json:"context_window"`
	RateLimits *LimitSnapshot `json:"rate_limits"`
}

// runStatusline prints the status bar: the user's previous status line, if chained, then today's cost, this session's cost, context and plan limits.
func runStatusline(cfg config, in io.Reader, out io.Writer) error {
	raw, _ := io.ReadAll(in)
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var st statusInput
	_ = json.Unmarshal(raw, &st)
	if prev := chainedStatusline(cfg.dataDir, raw); prev != "" {
		fmt.Fprintln(out, prev)
	}
	parts := []string{"tokenscope"}
	c := http.Client{Timeout: 400 * time.Millisecond}
	if st.RateLimits != nil {
		if b, err := json.Marshal(st.RateLimits); err == nil {
			if res, err := c.Post("http://"+cfg.addr+"/api/limits", "application/json", bytes.NewReader(b)); err == nil {
				res.Body.Close()
			}
		}
	}
	if res, err := c.Get("http://" + cfg.addr + "/api/today"); err == nil {
		var rows []struct {
			Cost float64 `json:"cost"`
		}
		if json.NewDecoder(res.Body).Decode(&rows) == nil {
			today := 0.0
			if len(rows) > 0 {
				today = rows[0].Cost
			}
			parts = append(parts, "hoje "+usd(today))
		}
		res.Body.Close()
	}
	parts = append(parts, "sessão "+usd(st.Cost.TotalCostUSD))
	if p := st.ContextWindow.UsedPercentage; p != nil {
		parts = append(parts, fmt.Sprintf("contexto %.0f%%", *p))
	}
	if rl := st.RateLimits; rl != nil {
		if rl.FiveHour.ok() {
			parts = append(parts, fmt.Sprintf("5h %.0f%% até %s", *rl.FiveHour.UsedPercentage, time.Unix(*rl.FiveHour.ResetsAt, 0).Format("15:04")))
		}
		if rl.SevenDay.ok() {
			parts = append(parts, fmt.Sprintf("semana %.0f%%", *rl.SevenDay.UsedPercentage))
		}
	}
	_, err := fmt.Fprintln(out, strings.Join(parts, " · "))
	return err
}

// chainedStatusline runs the status line command the user had before tokenscope, with the same input, and returns its output.
func chainedStatusline(dataDir string, input []byte) string {
	b, err := os.ReadFile(filepath.Join(dataDir, "statusline.prev"))
	cmdline := strings.TrimSpace(string(b))
	if err != nil || cmdline == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	if sh, err := exec.LookPath("bash"); err == nil {
		cmd = exec.CommandContext(ctx, sh, "-c", cmdline)
	} else if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/c", cmdline)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", cmdline)
	}
	cmd.Stdin = bytes.NewReader(input)
	hideWindow(cmd)
	outb, _ := cmd.Output()
	return strings.TrimRight(string(outb), "\r\n")
}

// runChain saves the user's previous status line command so tokenscope shows it above its own line; an empty command removes it.
func runChain(cfg config, cmdline string) error {
	path := filepath.Join(cfg.dataDir, "statusline.prev")
	cmdline = strings.TrimSpace(cmdline)
	if cmdline == "" || strings.Contains(cmdline, "tokenscope") {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		fmt.Println("Nenhuma barra anterior encadeada.")
		return nil
	}
	if err := os.MkdirAll(cfg.dataDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(cmdline+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Println("Barra anterior encadeada: ela continua aparecendo acima da linha do tokenscope.")
	return nil
}
