package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func ptrF(v float64) *float64 { return &v }
func ptrI(v int64) *int64     { return &v }

func snap(five float64, fiveReset int64, week float64, weekReset int64) LimitSnapshot {
	return LimitSnapshot{
		FiveHour: &LimitWindow{UsedPercentage: ptrF(five), ResetsAt: ptrI(fiveReset)},
		SevenDay: &LimitWindow{UsedPercentage: ptrF(week), ResetsAt: ptrI(weekReset)},
	}
}

func TestLimitsRecordProjectAndExplain(t *testing.T) {
	db, err := OpenStore(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	reset := now + 2*3600
	start := reset - fiveHours
	weekReset := now + 3*86400

	if err := RecordLimits(db, snap(20, reset, 30, weekReset), start+2*3600); err != nil {
		t.Fatal(err)
	}
	if err := RecordLimits(db, snap(20, reset, 30, weekReset), start+2*3600+100); err != nil {
		t.Fatal(err)
	}
	if err := RecordLimits(db, snap(60, reset, 34, weekReset), now); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM limits`).Scan(&n)
	if n != 2 {
		t.Fatalf("leituras repetidas deveriam ser ignoradas: %d linhas", n)
	}

	for i := 0; i < 10; i++ {
		_, err := db.Exec(`INSERT INTO messages (key, source, session_id, project, model, ts, day, hour, weekday, input, cread, cost, cost_cr, sidechain)
			VALUES (?, 'claude', ?, '/p/app', 'claude-opus-5-5', ?, '2026-12-08', 10, 2, 1000, 300000, ?, ?, 0)`,
			"k"+string(rune('a'+i)), map[bool]string{true: "s1", false: "s2"}[i < 8], now-int64(i*60), 1.0, 0.8)
		if err != nil {
			t.Fatal(err)
		}
	}

	live := LiveLimits(db, now)
	five, _ := live["five_hour"].(map[string]any)
	if five == nil || five["pct"].(float64) != 60 {
		t.Fatalf("janela de 5 horas errada: %v", live)
	}
	eta, ok := five["eta"].(int64)
	if !ok || eta <= now || eta >= reset {
		t.Fatalf("previsão de estouro deveria cair antes do reinício: %v", five)
	}

	rep, err := LimitReport(db, now)
	if err != nil {
		t.Fatal(err)
	}
	tips, _ := rep["tips"].([]LimitTip)
	var titles []string
	for _, tp := range tips {
		titles = append(titles, tp.Title)
	}
	joined := strings.Join(titles, " | ")
	for _, want := range []string{"Nesse ritmo", "Uma sessão levou 80%", "Contexto médio", "claude-opus-5-5"} {
		if !strings.Contains(joined, want) {
			t.Errorf("faltou a dica %q em %q", want, joined)
		}
	}
	if h, _ := rep["five_hour_history"].([]map[string]any); len(h) != 1 {
		t.Errorf("histórico deveria ter uma janela: %v", rep["five_hour_history"])
	}
}

func TestStatuslineShowsLimitsAndChains(t *testing.T) {
	dir := t.TempDir()
	if err := runChain(config{dataDir: dir}, "echo minha barra"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "statusline.prev")); err != nil {
		t.Fatal(err)
	}
	reset := time.Date(2026, 12, 8, 15, 40, 0, 0, time.Local).Unix()
	in := strings.NewReader(`{"cost":{"total_cost_usd":1},"rate_limits":{"five_hour":{"used_percentage":42.4,"resets_at":` +
		itoa(reset) + `},"seven_day":{"used_percentage":18,"resets_at":` + itoa(reset+86400) + `}}}`)
	var out bytes.Buffer
	if err := runStatusline(config{addr: "127.0.0.1:1", dataDir: dir}, in, &out); err != nil {
		t.Fatal(err)
	}
	want := "minha barra\ntokenscope · sessão US$ 1,00 · 5h 42% até 15:40 · semana 18%\n"
	if out.String() != want {
		t.Fatalf("got %q, want %q", out.String(), want)
	}
	if err := runChain(config{dataDir: dir}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "statusline.prev")); !os.IsNotExist(err) {
		t.Fatal("chain vazio deveria remover a barra anterior")
	}
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }
