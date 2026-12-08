package main

import (
	"database/sql"
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	fiveHours = 5 * 3600
	sevenDays = 7 * 86400
)

// LimitWindow is one plan usage window as Claude Code reports it to the status line.
type LimitWindow struct {
	UsedPercentage *float64 `json:"used_percentage"`
	ResetsAt       *int64   `json:"resets_at"`
}

// LimitSnapshot holds the 5-hour and weekly windows read at one moment.
type LimitSnapshot struct {
	FiveHour *LimitWindow `json:"five_hour"`
	SevenDay *LimitWindow `json:"seven_day"`
}

func (w *LimitWindow) ok() bool { return w != nil && w.UsedPercentage != nil && w.ResetsAt != nil }

// RecordLimits stores a snapshot, skipping it when nothing changed in the last five minutes.
func RecordLimits(db *sql.DB, s LimitSnapshot, now int64) error {
	var fp, wp sql.NullFloat64
	var fr, wr sql.NullInt64
	if s.FiveHour.ok() {
		fp, fr = sql.NullFloat64{Float64: *s.FiveHour.UsedPercentage, Valid: true}, sql.NullInt64{Int64: *s.FiveHour.ResetsAt, Valid: true}
	}
	if s.SevenDay.ok() {
		wp, wr = sql.NullFloat64{Float64: *s.SevenDay.UsedPercentage, Valid: true}, sql.NullInt64{Int64: *s.SevenDay.ResetsAt, Valid: true}
	}
	if !fp.Valid && !wp.Valid {
		return nil
	}
	var lts int64
	var lfp, lwp sql.NullFloat64
	var lfr, lwr sql.NullInt64
	err := db.QueryRow(`SELECT ts, five_pct, five_reset, week_pct, week_reset FROM limits ORDER BY ts DESC LIMIT 1`).Scan(&lts, &lfp, &lfr, &lwp, &lwr)
	if err == nil && now-lts < 300 && lfp == fp && lfr == fr && lwp == wp && lwr == wr {
		return nil
	}
	_, err = db.Exec(`INSERT OR REPLACE INTO limits (ts, five_pct, five_reset, week_pct, week_reset) VALUES (?, ?, ?, ?, ?)`, now, fp, fr, wp, wr)
	return err
}

type limitState struct {
	ts                 int64
	fivePct, weekPct   sql.NullFloat64
	fiveReset, weekRes sql.NullInt64
}

func lastLimits(db *sql.DB) (limitState, bool) {
	var l limitState
	err := db.QueryRow(`SELECT ts, five_pct, five_reset, week_pct, week_reset FROM limits ORDER BY ts DESC LIMIT 1`).
		Scan(&l.ts, &l.fivePct, &l.fiveReset, &l.weekPct, &l.weekRes)
	return l, err == nil
}

// fiveHourETA projects when the current 5-hour window reaches 100%, using the last hour of readings when there are enough.
func fiveHourETA(db *sql.DB, l limitState, now int64) (int64, bool) {
	if !l.fivePct.Valid || l.fivePct.Float64 <= 0 || l.fivePct.Float64 >= 100 {
		return 0, false
	}
	start := l.fiveReset.Int64 - fiveHours
	var t0 int64
	var p0 float64
	err := db.QueryRow(`SELECT ts, five_pct FROM limits WHERE five_reset BETWEEN ? AND ? AND ts >= ? AND five_pct IS NOT NULL ORDER BY ts LIMIT 1`,
		l.fiveReset.Int64-60, l.fiveReset.Int64+60, l.ts-3600).Scan(&t0, &p0)
	if err != nil || l.ts-t0 < 900 || l.fivePct.Float64 <= p0 {
		t0, p0 = start, 0
	}
	span := float64(l.ts - t0)
	if span < 600 {
		return 0, false
	}
	rate := (l.fivePct.Float64 - p0) / span
	if rate <= 0 {
		return 0, false
	}
	eta := l.ts + int64((100-l.fivePct.Float64)/rate)
	if eta >= l.fiveReset.Int64 {
		return 0, false
	}
	return eta, true
}

// LiveLimits returns the short view of both windows for the widget, or nil when no reading is valid.
func LiveLimits(db *sql.DB, now int64) map[string]any {
	l, ok := lastLimits(db)
	if !ok {
		return nil
	}
	res := map[string]any{"read_at": l.ts}
	if l.fivePct.Valid && l.fiveReset.Int64 > now {
		five := map[string]any{"pct": l.fivePct.Float64, "resets_at": l.fiveReset.Int64}
		if eta, ok := fiveHourETA(db, l, now); ok {
			five["eta"] = eta
		}
		res["five_hour"] = five
	}
	if l.weekPct.Valid && l.weekRes.Int64 > now {
		res["seven_day"] = map[string]any{"pct": l.weekPct.Float64, "resets_at": l.weekRes.Int64}
	}
	if res["five_hour"] == nil && res["seven_day"] == nil {
		return nil
	}
	return res
}

// windowBreakdown explains what consumed the interval [from, to): totals and the sessions, models, projects and tools that weigh most.
func windowBreakdown(db *sql.DB, from, to int64) (map[string]any, error) {
	out := map[string]any{"from": from, "to": to}
	queries := []struct{ key, sql string }{
		{"totals", `SELECT COALESCE(SUM(cost), 0) AS cost, COALESCE(SUM(input + output + cw5 + cw1h + cread), 0) AS tokens,
			COALESCE(SUM(cread), 0) AS cache_read_tokens, COUNT(*) AS responses, COUNT(DISTINCT session_id) AS sessions,
			COALESCE(AVG(input + cw5 + cw1h + cread), 0) AS avg_context,
			COALESCE(SUM(CASE WHEN sidechain = 1 THEN cost END), 0) AS subagent_cost,
			COALESCE(SUM(cost_cr), 0) AS cache_read_cost, COALESCE(SUM(cost_cw), 0) AS cache_write_cost
			FROM messages WHERE ts >= ? AND ts < ?`},
		{"sessions", `SELECT m.session_id AS id, m.project, COALESCE((SELECT title FROM titles WHERE session_id = m.session_id), s.first_prompt, '') AS first_prompt,
			SUM(m.cost) AS cost, SUM(m.input + m.output + m.cw5 + m.cw1h + m.cread) AS tokens,
			(SELECT COUNT(*) FROM compactions c WHERE c.session_id = m.session_id AND c.ts >= ? AND c.ts < ?) AS compactions,
			COUNT(*) AS responses, MAX(m.input + m.cw5 + m.cw1h + m.cread) AS peak_context, MIN(m.ts) AS first_ts, MAX(m.ts) AS last_ts
			FROM messages m LEFT JOIN sessions s ON s.id = m.session_id WHERE m.ts >= ? AND m.ts < ?
			GROUP BY m.session_id ORDER BY cost DESC LIMIT 8`},
		{"models", `SELECT model, SUM(cost) AS cost, SUM(input + output + cw5 + cw1h + cread) AS tokens, COUNT(*) AS responses FROM messages WHERE ts >= ? AND ts < ? GROUP BY model ORDER BY cost DESC LIMIT 6`},
		{"projects", `SELECT project, SUM(cost) AS cost, SUM(input + output + cw5 + cw1h + cread) AS tokens, COUNT(DISTINCT session_id) AS sessions FROM messages WHERE ts >= ? AND ts < ? GROUP BY project ORDER BY cost DESC LIMIT 6`},
		{"tools", `SELECT t.tool, COUNT(*) AS calls, SUM(t.result_chars) AS result_chars FROM tool_calls t JOIN messages m ON m.key = t.msg_key
			WHERE m.ts >= ? AND m.ts < ? GROUP BY t.tool ORDER BY result_chars DESC LIMIT 6`},
		{"hours", `SELECT (ts / 1800) * 1800 AS slot, SUM(cost) AS cost, SUM(input + output + cw5 + cw1h + cread) AS tokens FROM messages WHERE ts >= ? AND ts < ? GROUP BY slot ORDER BY slot`},
	}
	for _, q := range queries {
		args := []any{from, to}
		if q.key == "sessions" {
			args = []any{from, to, from, to}
		}
		rows, err := Rows(db, q.sql, args...)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", q.key, err)
		}
		out[q.key] = rows
	}
	return out, nil
}

// LimitReport returns the full analysis behind the Limits tab and the MCP tool.
func LimitReport(db *sql.DB, now int64) (map[string]any, error) {
	res := map[string]any{"now": now, "live": LiveLimits(db, now)}
	l, ok := lastLimits(db)
	if ok && l.fivePct.Valid && l.fiveReset.Int64 > now {
		start := l.fiveReset.Int64 - fiveHours
		b, err := windowBreakdown(db, start, now+1)
		if err != nil {
			return nil, err
		}
		res["five_hour_window"] = b
		eta, hasETA := fiveHourETA(db, l, now)
		res["tips"] = limitTips(b, l.fivePct.Float64, eta, hasETA, l.fiveReset.Int64)
	}
	if ok && l.weekPct.Valid && l.weekRes.Int64 > now {
		b, err := windowBreakdown(db, l.weekRes.Int64-sevenDays, now+1)
		if err != nil {
			return nil, err
		}
		delete(b, "hours")
		days, err := Rows(db, `SELECT day, SUM(cost) AS cost, SUM(input + output + cw5 + cw1h + cread) AS tokens FROM messages WHERE ts >= ? GROUP BY day ORDER BY day`, l.weekRes.Int64-sevenDays)
		if err != nil {
			return nil, err
		}
		b["days"] = days
		res["seven_day_window"] = b
	}
	hist, err := Rows(db, `WITH w AS (
			SELECT (five_reset + 30) / 60 * 60 AS reset, MAX(five_pct) AS max_pct,
				MIN(CASE WHEN five_pct >= 100 THEN ts END) AS hit_ts, MIN(ts) AS first_ts
			FROM limits WHERE five_reset IS NOT NULL AND ts >= ? GROUP BY (five_reset + 30) / 60)
		SELECT w.reset, w.max_pct, w.hit_ts, w.first_ts,
				(SELECT COALESCE(SUM(cost), 0) FROM messages WHERE ts >= w.reset - ? AND ts < MIN(w.reset, ?)) AS cost,
				(SELECT COALESCE(SUM(input + output + cw5 + cw1h + cread), 0) FROM messages WHERE ts >= w.reset - ? AND ts < MIN(w.reset, ?)) AS tokens,
				(SELECT COUNT(*) FROM compactions WHERE ts >= w.reset - ? AND ts < MIN(w.reset, ?)) AS compactions
		FROM w ORDER BY w.reset DESC LIMIT 40`, now-14*86400, fiveHours, now, fiveHours, now, fiveHours, now)
	if err != nil {
		return nil, err
	}
	res["five_hour_history"] = hist
	week, err := Rows(db, `SELECT MAX(ts) AS ts, MAX(week_pct) AS pct, MAX(week_reset) AS reset FROM limits
		WHERE week_pct IS NOT NULL AND ts >= ? GROUP BY ts / 3600 ORDER BY ts`, now-15*86400)
	if err != nil {
		return nil, err
	}
	res["seven_day_series"] = week
	month, err := Rows(db, `SELECT date(day, '-6 days', 'weekday 1') AS week, SUM(cost) AS cost, SUM(input + output + cw5 + cw1h + cread) AS tokens
		FROM messages WHERE day >= date('now', 'localtime', '-63 days') GROUP BY week ORDER BY week`)
	if err != nil {
		return nil, err
	}
	res["weeks"] = month
	var mc, pc, mt, pt sql.NullFloat64
	_ = db.QueryRow(`SELECT SUM(cost), SUM(input + output + cw5 + cw1h + cread) FROM messages WHERE day >= strftime('%Y-%m-01', 'now', 'localtime')`).Scan(&mc, &mt)
	_ = db.QueryRow(`SELECT SUM(cost), SUM(input + output + cw5 + cw1h + cread) FROM messages WHERE day >= strftime('%Y-%m-01', 'now', 'localtime', '-1 month')
		AND day <= date('now', 'localtime', '-1 month')`).Scan(&pc, &pt)
	res["month"] = map[string]any{"cost": mc.Float64, "previous_same_point": pc.Float64, "tokens": mt.Float64, "previous_same_point_tokens": pt.Float64}
	return res, nil
}

// LimitTip is one explanation of what is draining the current 5-hour window, with what to do about it.
type LimitTip struct {
	Title  string  `json:"title"`
	Detail string  `json:"detail"`
	Action string  `json:"action"`
	Share  float64 `json:"share"`
}

func limitTips(b map[string]any, pctUsed float64, eta int64, hasETA bool, reset int64) []LimitTip {
	var tips []LimitTip
	tot := first(b["totals"])
	total := num(tot["cost"])
	if total <= 0 {
		return tips
	}
	if hasETA {
		left := time.Duration(reset-eta) * time.Second
		tips = append(tips, LimitTip{
			Title:  fmt.Sprintf("Nesse ritmo, a janela estoura às %s", time.Unix(eta, 0).Format("15:04")),
			Detail: fmt.Sprintf("Já foram %.0f%% da janela de 5 horas. Ela só reinicia às %s, então ficariam %s sem poder usar.", pctUsed, time.Unix(reset, 0).Format("15:04"), humanDuration(left)),
			Action: "Reduza o ritmo agora: feche sessões grandes, troque para um modelo mais leve nas tarefas simples e evite subagentes em paralelo.",
			Share:  pctUsed / 100,
		})
	}
	if ss, ok := b["sessions"].([]map[string]any); ok && len(ss) > 0 {
		s := ss[0]
		share := num(s["cost"]) / total
		if share >= 0.3 {
			name := str(s["first_prompt"])
			if name == "" {
				name = shortID(str(s["id"]))
			}
			tips = append(tips, LimitTip{
				Title: fmt.Sprintf("Uma sessão levou %.0f%% da janela", share*100),
				Detail: fmt.Sprintf("\"%s\" respondeu %d vezes nesta janela, com contexto de até %s tokens, relido a cada resposta.",
					truncate(name, 70), int(num(s["responses"])), compact(num(s["peak_context"]))),
				Action: "Quando mudar de assunto, comece uma sessão nova (/clear); se precisar continuar, use /compact antes de seguir.",
				Share:  share,
			})
		}
	}
	if avg := num(tot["avg_context"]); avg >= 150000 {
		share := num(tot["cache_read_cost"]) / total
		tips = append(tips, LimitTip{
			Title:  fmt.Sprintf("Contexto médio de %s tokens por resposta", compact(avg)),
			Detail: fmt.Sprintf("Reler a conversa custou %.0f%% da janela. Cada pergunta numa conversa longa pesa como reenviar tudo de novo.", share*100),
			Action: "Mantenha as sessões curtas e focadas, e peça ao Claude para ler só os trechos de arquivo que precisa.",
			Share:  share,
		})
	}
	if share := num(tot["subagent_cost"]) / total; share >= 0.25 {
		tips = append(tips, LimitTip{
			Title:  fmt.Sprintf("Subagentes consumiram %.0f%% da janela", share*100),
			Detail: "Cada subagente abre o próprio contexto e consome a mesma janela de 5 horas que a conversa principal.",
			Action: "Peça menos agentes em paralelo e prefira buscas diretas quando a resposta está em poucos arquivos.",
			Share:  share,
		})
	}
	if ms, ok := b["models"].([]map[string]any); ok && len(ms) > 0 {
		share := num(ms[0]["cost"]) / total
		if share >= 0.7 && len(ms) >= 1 && isHeavyModel(str(ms[0]["model"])) {
			tips = append(tips, LimitTip{
				Title:  fmt.Sprintf("%s fez %.0f%% do consumo", str(ms[0]["model"]), share*100),
				Detail: "Os modelos maiores gastam a janela mais rápido por resposta.",
				Action: "Use /model para trocar para um modelo mais leve em tarefas simples, como renomear, formatar ou buscar.",
				Share:  share,
			})
		}
	}
	if ts, ok := b["tools"].([]map[string]any); ok && len(ts) > 0 {
		t := ts[0]
		if tok := num(t["result_chars"]) / 4; tok >= 200000 {
			tips = append(tips, LimitTip{
				Title:  fmt.Sprintf("%s devolveu %s tokens ao contexto", str(t["tool"]), compact(tok)),
				Detail: fmt.Sprintf("Foram %d chamadas nesta janela. Todo resultado fica no contexto e é relido nas respostas seguintes.", int(num(t["calls"]))),
				Action: "Peça resultados menores: filtros na busca, leitura de trechos em vez de arquivos inteiros, saída de comando resumida.",
				Share:  0,
			})
		}
	}
	return tips
}

func first(v any) map[string]any {
	if rows, ok := v.([]map[string]any); ok && len(rows) > 0 {
		return rows[0]
	}
	return map[string]any{}
}

func str(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func isHeavyModel(m string) bool {
	for _, k := range []string{"opus", "fable", "mythos"} {
		if strings.Contains(strings.ToLower(m), k) {
			return true
		}
	}
	return false
}

func humanDuration(d time.Duration) string {
	m := int(math.Round(d.Minutes()))
	if m < 60 {
		return fmt.Sprintf("%d min", m)
	}
	if m%60 == 0 {
		return fmt.Sprintf("%d h", m/60)
	}
	return fmt.Sprintf("%d h %02d min", m/60, m%60)
}
