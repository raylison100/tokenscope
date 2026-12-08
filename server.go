package main

import (
	"database/sql"
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"strings"
)

//go:embed web
var webFS embed.FS

type Server struct {
	db      *sql.DB
	scanner *Scanner
	roots   []Root
}

// Handler returns the HTTP routes of the dashboard and its JSON API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	static, _ := fs.Sub(webFS, "web")
	mux.Handle("/", http.FileServer(http.FS(static)))
	mux.HandleFunc("/api/filters", s.handleFilters)
	mux.HandleFunc("/api/overview", s.handleOverview)
	mux.HandleFunc("/api/today", s.handleToday)
	mux.HandleFunc("/api/scan", s.handleScan)
	return localOnly(mux)
}

// localOnly rejects requests whose Host header is not a loopback name, blocking DNS rebinding.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if i := strings.LastIndex(host, ":"); i > 0 && !strings.HasSuffix(host, "]") {
			host = host[:i]
		}
		switch host {
		case "localhost", "127.0.0.1", "[::1]":
		default:
			http.Error(w, "acesso permitido só pela própria máquina", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); strings.HasPrefix(origin, "chrome-extension://") {
			w.Header().Set("Access-Control-Allow-Origin", origin)
		}
		next.ServeHTTP(w, r)
	})
}

type filter struct {
	where string
	args  []any
}

func parseFilter(r *http.Request) filter {
	q := r.URL.Query()
	var conds []string
	var args []any
	if v := q.Get("from"); v != "" {
		conds = append(conds, "day >= ?")
		args = append(args, v)
	}
	if v := q.Get("to"); v != "" {
		conds = append(conds, "day <= ?")
		args = append(args, v)
	}
	if v := q.Get("source"); v != "" {
		conds = append(conds, "source = ?")
		args = append(args, v)
	}
	if v := q.Get("project"); v != "" {
		conds = append(conds, "project = ?")
		args = append(args, v)
	}
	where := "1=1"
	if len(conds) > 0 {
		where = strings.Join(conds, " AND ")
	}
	return filter{where: where, args: args}
}

func (s *Server) rows(query string, args ...any) ([]map[string]any, error) {
	rs, err := s.db.Query(query, args...)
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

func writeJSON(w http.ResponseWriter, v any, err error) {
	if err != nil {
		log.Printf("erro na API: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleFilters(w http.ResponseWriter, r *http.Request) {
	res := map[string]any{"roots": s.roots}
	var err error
	if res["sources"], err = s.rows(`SELECT source, COUNT(*) AS messages FROM messages GROUP BY source ORDER BY messages DESC`); err != nil {
		writeJSON(w, nil, err)
		return
	}
	if res["projects"], err = s.rows(`SELECT project, SUM(cost) AS cost FROM messages GROUP BY project ORDER BY cost DESC`); err != nil {
		writeJSON(w, nil, err)
		return
	}
	if res["range"], err = s.rows(`SELECT MIN(day) AS first, MAX(day) AS last FROM messages`); err != nil {
		writeJSON(w, nil, err)
		return
	}
	var last sql.NullString
	_ = s.db.QueryRow(`SELECT v FROM meta WHERE k = 'last_scan'`).Scan(&last)
	res["last_scan"] = last.String
	writeJSON(w, res, nil)
}

const tokenSum = `SUM(input) AS input, SUM(output) AS output, SUM(cw5 + cw1h) AS cache_write, SUM(cread) AS cache_read,
	SUM(cost) AS cost, SUM(cost_in) AS cost_in, SUM(cost_out) AS cost_out, SUM(cost_cw) AS cost_cw, SUM(cost_cr) AS cost_cr`

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	f := parseFilter(r)
	res := map[string]any{}
	queries := []struct{ key, sql string }{
		{"totals", `SELECT ` + tokenSum + `, COUNT(*) AS messages, COUNT(DISTINCT session_id) AS sessions,
			AVG(input + cw5 + cw1h + cread) AS avg_context FROM messages WHERE ` + f.where},
		{"daily", `SELECT day, ` + tokenSum + `, COUNT(*) AS messages FROM messages WHERE ` + f.where + ` GROUP BY day ORDER BY day`},
		{"projects", `SELECT project, ` + tokenSum + `, COUNT(DISTINCT session_id) AS sessions FROM messages WHERE ` + f.where +
			` GROUP BY project ORDER BY cost DESC LIMIT 12`},
		{"models", `SELECT model, ` + tokenSum + `, COUNT(*) AS messages FROM messages WHERE ` + f.where + ` GROUP BY model ORDER BY cost DESC`},
		{"agents", `SELECT CASE WHEN sidechain = 0 THEN 'Conversa principal' ELSE 'Subagente: ' || COALESCE(NULLIF(agent, ''), 'sem nome') END AS agent, ` +
			tokenSum + `, COUNT(*) AS messages FROM messages WHERE ` + f.where + ` GROUP BY 1 ORDER BY cost DESC LIMIT 10`},
		{"entrypoints", `SELECT COALESCE(NULLIF(entrypoint, ''), 'desconhecido') AS entrypoint, ` + tokenSum +
			` FROM messages WHERE ` + f.where + ` GROUP BY 1 ORDER BY cost DESC`},
		{"heatmap", `SELECT weekday, hour, SUM(cost) AS cost, COUNT(*) AS messages FROM messages WHERE ` + f.where + ` GROUP BY weekday, hour`},
		{"sessions", `SELECT m.session_id, m.project, MAX(m.branch) AS branch, MIN(m.ts) AS started, MAX(m.ts) AS ended,
			SUM(m.cost) AS cost, COUNT(*) AS messages, MAX(m.input + m.cw5 + m.cw1h + m.cread) AS peak_context,
			COALESCE(s.first_prompt, '') AS prompt
			FROM (SELECT * FROM messages WHERE ` + f.where + `) m LEFT JOIN sessions s ON s.id = m.session_id
			GROUP BY m.session_id ORDER BY cost DESC LIMIT 15`},
		{"tools", `SELECT tool, COUNT(*) AS calls, SUM(result_chars) AS result_chars, SUM(input_chars) AS input_chars, SUM(is_error) AS errors
			FROM tool_calls WHERE ` + f.where + ` GROUP BY tool ORDER BY result_chars DESC LIMIT 20`},
		{"mcp", `SELECT server, COUNT(*) AS calls, SUM(result_chars) AS result_chars, SUM(is_error) AS errors
			FROM tool_calls WHERE server <> '' AND ` + f.where + ` GROUP BY server ORDER BY result_chars DESC LIMIT 12`},
		{"skills", `SELECT skill, COUNT(*) AS calls FROM tool_calls WHERE skill <> '' AND ` + f.where + ` GROUP BY skill ORDER BY calls DESC LIMIT 12`},
	}
	for _, q := range queries {
		args := f.args
		v, err := s.rows(q.sql, args...)
		if err != nil {
			writeJSON(w, nil, err)
			return
		}
		res[q.key] = v
	}
	writeJSON(w, res, nil)
}

func (s *Server) handleToday(w http.ResponseWriter, r *http.Request) {
	v, err := s.rows(`SELECT day, ` + tokenSum + `, COUNT(DISTINCT session_id) AS sessions FROM messages
		WHERE day = strftime('%Y-%m-%d', 'now', 'localtime') GROUP BY day`)
	writeJSON(w, v, err)
}

func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "use POST", http.StatusMethodNotAllowed)
		return
	}
	st, err := s.scanner.ScanAll()
	writeJSON(w, map[string]any{"files": st.Files, "changed": st.Changed, "bytes": st.Bytes, "messages": st.Messages,
		"seconds": st.Duration.Seconds()}, err)
}
