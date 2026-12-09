package main

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"
)

type Query struct {
	From    string
	To      string
	Source  string
	Project string
	Order   string
}

// orderBy returns the column rankings sort by: tokens when asked, cost otherwise.
func (q Query) orderBy() string {
	if q.Order == "tokens" {
		return "tokens"
	}
	return "cost"
}

// QueryForDays builds a query covering the last n days including today; n <= 0 means all history.
func QueryForDays(n int) Query {
	if n <= 0 {
		return Query{}
	}
	return Query{From: time.Now().AddDate(0, 0, -(n - 1)).Format("2006-01-02")}
}

func (q Query) where() (string, []any) {
	var conds []string
	var args []any
	add := func(cond, v string) {
		if v != "" {
			conds = append(conds, cond)
			args = append(args, v)
		}
	}
	add("day >= ?", q.From)
	add("day <= ?", q.To)
	add("source = ?", q.Source)
	add("project = ?", q.Project)
	if len(conds) == 0 {
		return "1=1", nil
	}
	return strings.Join(conds, " AND "), args
}

// Rows runs a query and returns each row as a column-name map.
func Rows(db *sql.DB, query string, args ...any) ([]map[string]any, error) {
	rs, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	cols, _ := rs.Columns()
	out := []map[string]any{}
	for rs.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rs.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := map[string]any{}
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				row[c] = string(b)
			} else {
				row[c] = vals[i]
			}
		}
		out = append(out, row)
	}
	return out, rs.Err()
}

const tokenSum = `SUM(input + output + cw5 + cw1h + cread) AS tokens, SUM(input) AS input, SUM(output) AS output, SUM(cw5 + cw1h) AS cache_write, SUM(cread) AS cache_read,
	SUM(cost) AS cost, SUM(cost_in) AS cost_in, SUM(cost_out) AS cost_out, SUM(cost_cw) AS cost_cw, SUM(cost_cr) AS cost_cr`

// Overview returns every aggregate the dashboard shows for a filter.
func Overview(db *sql.DB, q Query) (map[string]any, error) {
	w, args := q.where()
	o := q.orderBy()
	queries := []struct{ key, sql string }{
		{"totals", `SELECT ` + tokenSum + `, COUNT(*) AS messages, COUNT(DISTINCT session_id) AS sessions,
			AVG(input + cw5 + cw1h + cread) AS avg_context FROM messages WHERE ` + w},
		{"daily", `SELECT day, ` + tokenSum + `, COUNT(*) AS messages FROM messages WHERE ` + w + ` GROUP BY day ORDER BY day`},
		{"projects", `SELECT project, ` + tokenSum + `, COUNT(DISTINCT session_id) AS sessions FROM messages WHERE ` + w +
			` GROUP BY project ORDER BY ` + o + ` DESC LIMIT 15`},
		{"models", `SELECT model, ` + tokenSum + `, COUNT(*) AS messages FROM messages WHERE ` + w + ` GROUP BY model ORDER BY ` + o + ` DESC`},
		{"agents", `SELECT CASE WHEN sidechain = 0 THEN 'Conversa principal' ELSE 'Subagente: ' || COALESCE(NULLIF(agent, ''), 'sem nome') END AS agent, ` +
			tokenSum + `, COUNT(*) AS messages FROM messages WHERE ` + w + ` GROUP BY 1 ORDER BY ` + o + ` DESC LIMIT 10`},
		{"entrypoints", `SELECT COALESCE(NULLIF(entrypoint, ''), 'desconhecido') AS entrypoint, ` + tokenSum +
			` FROM messages WHERE ` + w + ` GROUP BY 1 ORDER BY ` + o + ` DESC`},
		{"efforts", `SELECT COALESCE(NULLIF(effort, ''), 'padrão') AS effort, ` + tokenSum + `, COUNT(*) AS messages
			FROM messages WHERE ` + w + ` GROUP BY 1 ORDER BY ` + o + ` DESC`},
		{"context_buckets", `SELECT CASE WHEN ctx < 100000 THEN 0 WHEN ctx < 300000 THEN 1 WHEN ctx < 600000 THEN 2 ELSE 3 END AS bucket,
			SUM(cost) AS cost, SUM(tokens) AS tokens, COUNT(*) AS messages
			FROM (SELECT cost, input + output + cw5 + cw1h + cread AS tokens, input + cw5 + cw1h + cread AS ctx FROM messages WHERE ` + w + `)
			GROUP BY 1 ORDER BY 1`},
		{"heatmap", `SELECT weekday, hour, SUM(cost) AS cost, SUM(input + output + cw5 + cw1h + cread) AS tokens, COUNT(*) AS messages FROM messages WHERE ` + w + ` GROUP BY weekday, hour`},
		{"sessions", `SELECT m.session_id, m.project, MAX(m.branch) AS branch, MIN(m.ts) AS started, MAX(m.ts) AS ended,
			SUM(m.cost) AS cost, SUM(m.input + m.output + m.cw5 + m.cw1h + m.cread) AS tokens, SUM(m.cread) AS cache_read,
			COUNT(*) AS messages, MAX(m.input + m.cw5 + m.cw1h + m.cread) AS peak_context,
			COALESCE((SELECT title FROM titles WHERE session_id = m.session_id), s.first_prompt, '') AS prompt,
			(SELECT COUNT(*) FROM compactions c WHERE c.session_id = m.session_id) AS compactions
			FROM (SELECT * FROM messages WHERE ` + w + `) m LEFT JOIN sessions s ON s.id = m.session_id
			GROUP BY m.session_id ORDER BY ` + o + ` DESC LIMIT 25`},
		{"compactions", `SELECT COUNT(*) AS total, COALESCE(SUM(kind = 'auto'), 0) AS auto, COUNT(DISTINCT session_id) AS sessions,
			COALESCE(SUM(pre_tokens - post_tokens), 0) AS dropped FROM compactions WHERE ` + w},
		{"tools", `SELECT tool, COUNT(*) AS calls, SUM(result_chars) AS result_chars, SUM(input_chars) AS input_chars, SUM(is_error) AS errors
			FROM tool_calls WHERE ` + w + ` GROUP BY tool ORDER BY result_chars DESC LIMIT 15`},
		{"mcp", `SELECT server, COUNT(*) AS calls, SUM(result_chars) AS result_chars, SUM(is_error) AS errors
			FROM tool_calls WHERE server <> '' AND ` + w + ` GROUP BY server ORDER BY result_chars DESC LIMIT 12`},
		{"skills", `SELECT skill, COUNT(*) AS calls FROM tool_calls WHERE skill <> '' AND ` + w + ` GROUP BY skill ORDER BY calls DESC LIMIT 12`},
		{"commands", `SELECT command, COUNT(*) AS calls, SUM(result_chars) AS result_chars, SUM(is_error) AS errors,
			SUM(tool = 'PowerShell') AS powershell FROM tool_calls WHERE command <> '' AND ` + w + ` GROUP BY command ORDER BY result_chars DESC LIMIT 20`},
	}
	res := map[string]any{}
	for _, qq := range queries {
		v, err := Rows(db, qq.sql, args...)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", qq.key, err)
		}
		res[qq.key] = v
	}
	ins, err := Insights(db, q)
	if err != nil {
		return nil, fmt.Errorf("insights: %w", err)
	}
	res["insights"] = ins
	return res, nil
}

type Insight struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	Detail    string  `json:"detail"`
	Action    string  `json:"action"`
	CostUSD   float64 `json:"cost_usd"`
	Share     float64 `json:"share"`
	Tokens    float64 `json:"tokens,omitempty"`
	TokShare  float64 `json:"token_share,omitempty"`
	SavingUSD float64 `json:"saving_usd,omitempty"`
}

const (
	longSessionContext = 300_000
	heavyToolTokens    = 200_000
	cacheRebuildTokens = 50_000
)

// Insights lists the patterns that concentrate spending in the filtered period, largest first.
func Insights(db *sql.DB, q Query) ([]Insight, error) {
	w, args := q.where()
	var total, cr, cw, avgCtx, totTok, crTok, cwTok sql.NullFloat64
	var msgs sql.NullInt64
	if err := db.QueryRow(`SELECT SUM(cost), SUM(cost_cr), SUM(cost_cw), AVG(input + cw5 + cw1h + cread), COUNT(*),
		SUM(input + output + cw5 + cw1h + cread), SUM(cread), SUM(cw5 + cw1h)
		FROM messages WHERE `+w, args...).Scan(&total, &cr, &cw, &avgCtx, &msgs, &totTok, &crTok, &cwTok); err != nil {
		return nil, err
	}
	out := []Insight{}
	if total.Float64 <= 0 {
		return out, nil
	}
	share := func(v float64) float64 { return v / total.Float64 }
	tshare := func(v float64) float64 {
		if totTok.Float64 <= 0 {
			return 0
		}
		return v / totTok.Float64
	}

	var nLong int
	var longCost, longTok sql.NullFloat64
	if err := db.QueryRow(`SELECT COUNT(*), SUM(cost), SUM(tokens) FROM (
			SELECT session_id, SUM(cost) AS cost, SUM(input + output + cw5 + cw1h + cread) AS tokens, MAX(input + cw5 + cw1h + cread) AS peak
			FROM messages WHERE `+w+` GROUP BY session_id) WHERE peak > ?`, append(args, longSessionContext)...).Scan(&nLong, &longCost, &longTok); err != nil {
		return nil, err
	}
	if nLong > 0 && share(longCost.Float64) > 0.2 {
		out = append(out, Insight{
			ID:       "long_sessions",
			Title:    "Sessões longas demais",
			Detail:   fmt.Sprintf("%d sessões passaram de %s tokens de contexto e somam %s (%s do total). A cada resposta o modelo relê a conversa inteira, então o custo de cada pergunta cresce com o tamanho da sessão.", nLong, compact(longSessionContext), usd(longCost.Float64), pct(share(longCost.Float64))),
			Action:   "Uma sessão por tarefa; /clear ao trocar de assunto; /compact quando a conversa ficar longa; leitura extensa (explorar código, logs) em subagente, que devolve só a conclusão.",
			CostUSD:  longCost.Float64,
			Share:    share(longCost.Float64),
			Tokens:   longTok.Float64,
			TokShare: tshare(longTok.Float64),
		})
	}

	if share(cr.Float64) > 0.4 {
		out = append(out, Insight{
			ID:       "context_reread",
			Title:    "A maior parte do gasto é reler o contexto",
			Detail:   fmt.Sprintf("Leitura de cache custou %s (%s do total). O contexto médio enviado por resposta é de %s tokens.", usd(cr.Float64), pct(share(cr.Float64)), compact(avgCtx.Float64)),
			Action:   "Reduza o que entra em toda resposta: CLAUDE.md e memórias enxutos, só os MCPs necessários ligados no projeto, resultados de ferramenta curtos e sessões mais curtas.",
			CostUSD:  cr.Float64,
			Share:    share(cr.Float64),
			Tokens:   crTok.Float64,
			TokShare: tshare(crTok.Float64),
		})
	}

	var nRebuild int
	var rebuildCost sql.NullFloat64
	if err := db.QueryRow(`SELECT COUNT(*), SUM(cost_cw) FROM messages WHERE `+w+` AND cw5 + cw1h > ?`,
		append(args, cacheRebuildTokens)...).Scan(&nRebuild, &rebuildCost); err != nil {
		return nil, err
	}
	if share(cw.Float64) > 0.2 {
		out = append(out, Insight{
			ID:       "cache_rebuild",
			Title:    "Contexto reescrito no cache com frequência",
			Detail:   fmt.Sprintf("Escrita de cache custou %s (%s do total). Em %d respostas mais de %s tokens foram reescritos de uma vez (%s), o que acontece quando o cache expira ou o começo da conversa muda.", usd(cw.Float64), pct(share(cw.Float64)), nRebuild, compact(cacheRebuildTokens), usd(rebuildCost.Float64)),
			Action:   "Evite retomar sessões grandes depois de muito tempo parado, trocar de modelo ou de esforço no meio da sessão, editar CLAUDE.md ou ligar e desligar MCPs com a conversa em andamento. Para retomar, prefira sessão nova com um resumo.",
			CostUSD:  cw.Float64,
			Share:    share(cw.Float64),
			Tokens:   cwTok.Float64,
			TokShare: tshare(cwTok.Float64),
		})
	}

	heavy, err := Rows(db, `SELECT tool, COUNT(*) AS calls, SUM(result_chars) / 4 AS tokens, SUM(result_chars) / 4 / COUNT(*) AS avg_tokens
		FROM tool_calls WHERE `+w+` GROUP BY tool HAVING tokens >= ? ORDER BY tokens DESC LIMIT 4`, append(args, heavyToolTokens)...)
	if err != nil {
		return nil, err
	}
	if len(heavy) > 0 {
		var parts []string
		for _, h := range heavy {
			parts = append(parts, fmt.Sprintf("%s (%s tokens em %s chamadas, média de %s)", h["tool"], compact(num(h["tokens"])), compact(num(h["calls"])), compact(num(h["avg_tokens"]))))
		}
		out = append(out, Insight{
			ID:     "heavy_tools",
			Title:  "Ferramentas que devolvem resultados grandes",
			Detail: "Cada resultado entra no contexto e é relido em todas as respostas seguintes da sessão: " + strings.Join(parts, "; ") + ".",
			Action: "Read com offset/limit em arquivo grande; Bash com saída filtrada (grep, head, tail, --quiet); MCP com filtros e paginação; no navegador, texto da página em vez de captura de tela; e pesquisa ampla em subagente.",
		})
	}

	var sideCost, sideTok sql.NullFloat64
	if err := db.QueryRow(`SELECT SUM(cost), SUM(input + output + cw5 + cw1h + cread) FROM messages WHERE `+w+` AND sidechain = 1`, args...).Scan(&sideCost, &sideTok); err != nil {
		return nil, err
	}
	if share(sideCost.Float64) > 0.25 {
		out = append(out, Insight{
			ID:       "subagents",
			Title:    "Subagentes pesam no total",
			Detail:   fmt.Sprintf("Subagentes custaram %s (%s do total).", usd(sideCost.Float64), pct(share(sideCost.Float64))),
			Action:   "Use subagente para trabalho que lê muito e devolve pouco; para tarefas curtas, faça na conversa principal. Modelo mais barato e esforço menor nos subagentes também reduzem o custo.",
			CostUSD:  sideCost.Float64,
			Share:    share(sideCost.Float64),
			Tokens:   sideTok.Float64,
			TokShare: tshare(sideTok.Float64),
		})
	}

	models, err := Rows(db, `SELECT model, speed, SUM(input) AS input, SUM(output) AS output, SUM(cw5) AS cw5, SUM(cw1h) AS cw1h,
		SUM(cread) AS cread, SUM(cost) AS cost FROM messages WHERE `+w+` GROUP BY model, speed`, args...)
	if err != nil {
		return nil, err
	}
	if pricing != nil {
		base := pricing.Rates("claude-opus-5-5", "")
		var extra, saving float64
		var names []string
		for _, m := range models {
			alt := num(m["input"])*base.In + num(m["output"])*base.Out + num(m["cw5"])*base.CW5 + num(m["cw1h"])*base.CW1h + num(m["cread"])*base.CR
			c := num(m["cost"])
			if c-alt > 0.01*total.Float64 {
				extra += c
				saving += c - alt
				label := fmt.Sprint(m["model"])
				if m["speed"] == "fast" {
					label += " (rápido)"
				}
				names = append(names, label)
			}
		}
		if saving > 0 {
			out = append(out, Insight{
				ID:        "model_choice",
				Title:     "Modelos mais caros que o padrão",
				Detail:    fmt.Sprintf("%s custaram %s. Com Opus 5.5 em velocidade normal teriam custado %s a menos.", strings.Join(names, ", "), usd(extra), usd(saving)),
				Action:    "Deixe o modelo mais caro e o modo rápido para o que realmente precisa deles; para o dia a dia, o modelo padrão com esforço ajustado à tarefa.",
				CostUSD:   extra,
				Share:     share(extra),
				SavingUSD: saving,
			})
		}
	}

	var nComp, nAuto, nSess int
	var dropped sql.NullFloat64
	if err := db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(kind = 'auto'), 0), COUNT(DISTINCT session_id), SUM(pre_tokens - post_tokens)
		FROM compactions WHERE `+w, args...).Scan(&nComp, &nAuto, &nSess, &dropped); err != nil {
		return nil, err
	}
	if nAuto > 0 {
		out = append(out, Insight{
			ID:     "compactions",
			Title:  "Conversas que encheram o contexto",
			Detail: fmt.Sprintf("O contexto foi compactado %d vezes em %d sessões (%d automáticas, quando a conversa chegou ao limite). Cada compactação descartou em média %s tokens de histórico.", nComp, nSess, nAuto, compact(dropped.Float64/float64(max(nComp, 1)))),
			Action: "Compactação automática é sinal de sessão longa demais: divida a tarefa, use /clear ao trocar de assunto e rode /compact você mesmo num ponto de parada, antes de chegar ao limite.",
		})
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].CostUSD > out[j].CostUSD })
	return out, nil
}

// Ranking returns the top spenders of the period grouped by one dimension.
func Ranking(db *sql.DB, q Query, dim string, limit int) ([]map[string]any, error) {
	if limit <= 0 || limit > 100 {
		limit = 15
	}
	w, args := q.where()
	o := q.orderBy()
	args = append(args, limit)
	groups := map[string]string{
		"project": "project",
		"model":   "model",
		"day":     "day",
		"hour":    "hour",
		"origin":  "entrypoint",
		"effort":  "effort",
		"branch":  "project || ' @ ' || branch",
		"agent":   "CASE WHEN sidechain = 0 THEN 'principal' ELSE 'subagente: ' || COALESCE(NULLIF(agent, ''), 'sem nome') END",
		"source":  "source",
		"weekday": "weekday",
	}
	switch dim {
	case "session":
		return Rows(db, `SELECT m.session_id, m.project, SUM(m.cost) AS cost, SUM(m.input + m.output + m.cw5 + m.cw1h + m.cread) AS tokens,
			COUNT(*) AS responses, MAX(m.input + m.cw5 + m.cw1h + m.cread) AS peak_context, MIN(m.day) AS day,
			COALESCE((SELECT title FROM titles WHERE session_id = m.session_id), s.first_prompt, '') AS first_prompt,
			(SELECT COUNT(*) FROM compactions c WHERE c.session_id = m.session_id) AS compactions
			FROM (SELECT * FROM messages WHERE `+w+`) m LEFT JOIN sessions s ON s.id = m.session_id
			GROUP BY m.session_id ORDER BY `+o+` DESC LIMIT ?`, args...)
	case "tool", "mcp_server", "skill", "command":
		col := map[string]string{"tool": "tool", "mcp_server": "server", "skill": "skill", "command": "command"}[dim]
		return Rows(db, `SELECT `+col+` AS name, COUNT(*) AS calls, SUM(result_chars) / 4 AS result_tokens_est,
			SUM(result_chars) / 4 / COUNT(*) AS avg_result_tokens_est, SUM(is_error) AS errors
			FROM tool_calls WHERE `+col+` <> '' AND `+w+` GROUP BY 1 ORDER BY result_tokens_est DESC, calls DESC LIMIT ?`, args...)
	}
	expr, ok := groups[dim]
	if !ok {
		return nil, fmt.Errorf("dimensão desconhecida %q", dim)
	}
	return Rows(db, `SELECT `+expr+` AS name, `+tokenSum+`, COUNT(*) AS responses, COUNT(DISTINCT session_id) AS sessions
		FROM messages WHERE `+w+` GROUP BY 1 ORDER BY `+o+` DESC LIMIT ?`, args...)
}

// SessionDetail explains where one session spent: its costliest responses, its tools and how its context grew.
func SessionDetail(db *sql.DB, id string) (map[string]any, error) {
	if id == "" {
		return nil, fmt.Errorf("informe o id da sessão")
	}
	var full string
	if err := db.QueryRow(`SELECT session_id FROM messages WHERE session_id LIKE ? GROUP BY session_id LIMIT 1`, id+"%").Scan(&full); err != nil {
		return nil, fmt.Errorf("sessão %s não encontrada", id)
	}
	summary, err := Rows(db, `SELECT m.session_id, m.project, MAX(m.branch) AS branch, MIN(m.ts) AS started, MAX(m.ts) AS ended,
		COUNT(*) AS responses, `+tokenSum+`, MAX(m.input + m.cw5 + m.cw1h + m.cread) AS peak_context,
		SUM(CASE WHEN m.sidechain = 1 THEN m.cost ELSE 0 END) AS subagent_cost,
		SUM(CASE WHEN m.sidechain = 1 THEN m.input + m.output + m.cw5 + m.cw1h + m.cread ELSE 0 END) AS subagent_tokens,
		GROUP_CONCAT(DISTINCT m.model) AS models, COALESCE((SELECT title FROM titles WHERE session_id = m.session_id), s.first_prompt, '') AS first_prompt
		FROM messages m LEFT JOIN sessions s ON s.id = m.session_id WHERE m.session_id = ?`, full)
	if err != nil {
		return nil, err
	}
	top, err := Rows(db, `SELECT datetime(m.ts, 'unixepoch', 'localtime') AS at, m.model, m.sidechain,
		m.input + m.cw5 + m.cw1h + m.cread AS context, m.cw5 + m.cw1h AS cache_write, m.output, m.cost,
		(SELECT GROUP_CONCAT(tool, ', ') FROM tool_calls t WHERE t.msg_key = m.key) AS tools_called
		FROM messages m WHERE m.session_id = ? ORDER BY m.cost DESC LIMIT 15`, full)
	if err != nil {
		return nil, err
	}
	tools, err := Rows(db, `SELECT tool, COUNT(*) AS calls, SUM(result_chars) / 4 AS result_tokens_est, MAX(result_chars) / 4 AS largest_result_tokens_est
		FROM tool_calls WHERE session_id = ? GROUP BY tool ORDER BY result_tokens_est DESC LIMIT 15`, full)
	if err != nil {
		return nil, err
	}
	ctx, err := Rows(db, `SELECT key, ts, input + cw5 + cw1h + cread AS context FROM messages WHERE session_id = ? AND sidechain = 0 ORDER BY ts`, full)
	if err != nil {
		return nil, err
	}
	comps, err := Rows(db, `SELECT ts, kind, pre_tokens, post_tokens FROM compactions WHERE session_id = ? ORDER BY ts`, full)
	if err != nil {
		return nil, err
	}
	var curve []map[string]any
	type jump struct {
		i         int
		ts, delta float64
		prevKey   string
	}
	var jumps []jump
	resets := 0
	prev := 0.0
	step := len(ctx)/60 + 1
	for i, r := range ctx {
		c := num(r["context"])
		if prev > 100_000 && c < prev*0.5 {
			resets++
		}
		if i > 0 && c-prev >= 5_000 {
			jumps = append(jumps, jump{i: i + 1, ts: num(r["ts"]), delta: c - prev, prevKey: str(ctx[i-1]["key"])})
		}
		prev = c
		if i%step == 0 || i == len(ctx)-1 {
			curve = append(curve, map[string]any{"response": i + 1, "ts": r["ts"], "context": c})
		}
	}
	sort.Slice(jumps, func(a, b int) bool { return jumps[a].delta > jumps[b].delta })
	var bigJumps []map[string]any
	for _, j := range jumps[:min(len(jumps), 8)] {
		var names sql.NullString
		var resTok sql.NullFloat64
		_ = db.QueryRow(`SELECT GROUP_CONCAT(tool, ', '), SUM(result_chars) / 4 FROM tool_calls WHERE msg_key = ?`, j.prevKey).Scan(&names, &resTok)
		bigJumps = append(bigJumps, map[string]any{"response": j.i, "ts": j.ts, "added": j.delta, "tools": names.String, "tool_tokens_est": resTok.Float64})
	}
	return map[string]any{
		"summary":               summary,
		"costliest_responses":   top,
		"tools":                 tools,
		"context_growth":        curve,
		"context_jumps":         bigJumps,
		"compactions":           comps,
		"compactions_or_resets": max(len(comps), resets),
	}, nil
}

var pricing *Pricing

func num(v any) float64 {
	switch x := v.(type) {
	case int64:
		return float64(x)
	case float64:
		return x
	case int:
		return float64(x)
	}
	return 0
}

func usd(v float64) string {
	s := fmt.Sprintf("%.2f", v)
	intPart, dec := s[:len(s)-3], s[len(s)-2:]
	var b strings.Builder
	for i, r := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 && intPart[i-1] != '-' {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	return "US$ " + b.String() + "," + dec
}

func pct(v float64) string {
	return strings.Replace(fmt.Sprintf("%.0f%%", v*100), ".", ",", 1)
}

func compact(v float64) string {
	switch {
	case v >= 1e9:
		return strings.Replace(fmt.Sprintf("%.1f bi", v/1e9), ".", ",", 1)
	case v >= 1e6:
		return strings.Replace(fmt.Sprintf("%.1f mi", v/1e6), ".", ",", 1)
	case v >= 1e3:
		return strings.Replace(fmt.Sprintf("%.0f mil", v/1e3), ".", ",", 1)
	}
	return fmt.Sprintf("%.0f", v)
}
