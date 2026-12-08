package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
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
		return nil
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

type statusInput struct {
	Cost struct {
		TotalCostUSD float64 `json:"total_cost_usd"`
	} `json:"cost"`
	ContextWindow struct {
		UsedPercentage *float64 `json:"used_percentage"`
	} `json:"context_window"`
}

// runStatusline prints one line for the Claude Code status bar: today's cost, this session's cost and context use.
func runStatusline(cfg config, in io.Reader, out io.Writer) error {
	var st statusInput
	br := bufio.NewReader(in)
	if b, _ := br.Peek(3); bytes.Equal(b, []byte{0xEF, 0xBB, 0xBF}) {
		_, _ = br.Discard(3)
	}
	_ = json.NewDecoder(br).Decode(&st)
	parts := []string{"tokenscope"}
	c := http.Client{Timeout: 400 * time.Millisecond}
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
	_, err := fmt.Fprintln(out, strings.Join(parts, " · "))
	return err
}
