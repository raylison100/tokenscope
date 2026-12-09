package main

import (
	"database/sql"
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

//go:embed web
var webFS embed.FS

type Server struct {
	addr    string
	dataDir string
	db      *sql.DB
	scanner *Scanner
	roots   []Root
	widget  atomic.Int64
}

// Handler returns the HTTP routes of the dashboard and its JSON API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	static, _ := fs.Sub(webFS, "web")
	files := http.FileServer(http.FS(static))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	}))
	mux.HandleFunc("/api/version", handleVersion)
	mux.HandleFunc("/api/quit", handleQuit)
	mux.HandleFunc("/api/update", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, checkUpdate(), nil) })
	mux.HandleFunc("/api/self-update", s.handleSelfUpdate)
	mux.HandleFunc("/api/tool", s.handleTool)
	mux.HandleFunc("/api/filters", s.handleFilters)
	mux.HandleFunc("/api/overview", s.handleOverview)
	mux.HandleFunc("/api/session", s.handleSession)
	mux.HandleFunc("/api/today", s.handleToday)
	mux.HandleFunc("/api/live", s.handleLive)
	mux.HandleFunc("/api/widget", s.handleWidget)
	mux.HandleFunc("/api/limits", s.handleLimits)
	mux.HandleFunc("/api/scan", s.handleScan)
	return localOnly(mux)
}

// handleVersion returns the version of the running service.
func handleVersion(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"version": version})
}

// handleQuit stops the service when asked by a local tokenscope command, never by a web page.
func handleQuit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.Header.Get("X-Tokenscope-Quit") != "1" || r.Header.Get("Origin") != "" {
		http.Error(w, "não permitido", http.StatusForbidden)
		return
	}
	w.WriteHeader(http.StatusNoContent)
	go func() {
		time.Sleep(200 * time.Millisecond)
		os.Exit(0)
	}()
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

func queryFromRequest(r *http.Request) Query {
	v := r.URL.Query()
	return Query{From: v.Get("from"), To: v.Get("to"), Source: v.Get("source"), Project: v.Get("project"), Order: v.Get("order")}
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
	if res["sources"], err = Rows(s.db, `SELECT source, COUNT(*) AS messages FROM messages GROUP BY source ORDER BY messages DESC`); err != nil {
		writeJSON(w, nil, err)
		return
	}
	if res["projects"], err = Rows(s.db, `SELECT project, SUM(cost) AS cost, SUM(input + output + cw5 + cw1h + cread) AS tokens FROM messages GROUP BY project ORDER BY tokens DESC`); err != nil {
		writeJSON(w, nil, err)
		return
	}
	var last sql.NullString
	_ = s.db.QueryRow(`SELECT v FROM meta WHERE k = 'last_scan'`).Scan(&last)
	res["last_scan"] = last.String
	writeJSON(w, res, nil)
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	v, err := Overview(s.db, queryFromRequest(r))
	writeJSON(w, v, err)
}

func (s *Server) handleTool(w http.ResponseWriter, r *http.Request) {
	v, err := ToolDetail(s.db, queryFromRequest(r), r.URL.Query().Get("kind"), r.URL.Query().Get("name"))
	writeJSON(w, v, err)
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	v, err := SessionDetail(s.db, r.URL.Query().Get("id"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, v, nil)
}

func (s *Server) handleToday(w http.ResponseWriter, r *http.Request) {
	v, err := Rows(s.db, `SELECT day, `+tokenSum+`, COUNT(DISTINCT session_id) AS sessions FROM messages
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

// handleLive returns what the floating widget shows: today's cost and the most recently active session.
func (s *Server) handleLive(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("w") == "1" {
		s.widget.Store(time.Now().Unix())
	}
	res := map[string]any{"today": 0.0, "session": nil}
	var today, todayTok sql.NullFloat64
	if err := s.db.QueryRow(`SELECT SUM(cost), SUM(input + output + cw5 + cw1h + cread) FROM messages WHERE day = strftime('%Y-%m-%d', 'now', 'localtime')`).Scan(&today, &todayTok); err != nil {
		writeJSON(w, nil, err)
		return
	}
	res["today"] = today.Float64
	res["today_tokens"] = todayTok.Float64
	res["limits"] = LiveLimits(s.db, time.Now().Unix())
	res["native"] = nativeWidget
	rows, err := Rows(s.db, `WITH last AS (SELECT session_id FROM messages WHERE sidechain = 0 ORDER BY ts DESC LIMIT 1)
		SELECT m.session_id AS id, m.project, SUM(m.cost) AS cost, SUM(m.input + m.output + m.cw5 + m.cw1h + m.cread) AS tokens, MAX(m.ts) AS last_ts,
		(SELECT COUNT(*) FROM compactions c WHERE c.session_id = m.session_id) AS compactions,
			(SELECT input + cw5 + cw1h + cread FROM messages WHERE session_id = m.session_id AND sidechain = 0 ORDER BY ts DESC LIMIT 1) AS context,
			(SELECT model FROM messages WHERE session_id = m.session_id AND sidechain = 0 ORDER BY ts DESC LIMIT 1) AS model,
			COALESCE((SELECT title FROM titles WHERE session_id = m.session_id), (SELECT first_prompt FROM sessions WHERE id = m.session_id), '') AS title
		FROM messages m WHERE m.session_id = (SELECT session_id FROM last) GROUP BY m.session_id, m.project`)
	if err != nil {
		writeJSON(w, nil, err)
		return
	}
	if len(rows) > 0 {
		res["session"] = rows[0]
	}
	writeJSON(w, res, nil)
}

// handleWidget reports whether a widget is open and whether it opens automatically.
// POST ?claim=1 reserves the next opening for the caller, answering open=false only to the one that should open it; a plain POST marks the widget closed.
func (s *Server) handleWidget(w http.ResponseWriter, r *http.Request) {
	auto := !widgetAutoOff(s.dataDir)
	q := r.URL.Query()
	if r.Method == http.MethodPost && q.Get("place") == "1" {
		s.widget.Store(time.Now().Unix())
		f := func(k string) float64 { v, _ := strconv.ParseFloat(q.Get(k), 64); return v }
		arrangeWidget(f("dw"), f("dh"), f("cw"), f("ch"), q.Get("pin") == "1")
		writeJSON(w, map[string]any{"open": true, "auto": auto, "native": nativeWidget}, nil)
		return
	}
	if r.Method == http.MethodPost && q.Get("claim") != "1" {
		s.widget.Store(0)
	}
	now := time.Now().Unix()
	last := s.widget.Load()
	open := now-last < widgetTimeout
	if r.Method == http.MethodPost && r.URL.Query().Get("claim") == "1" && auto && !open && !s.widget.CompareAndSwap(last, now) {
		open = true
	}
	writeJSON(w, map[string]any{"open": open, "auto": auto}, nil)
}

// handleLimits stores a plan limits reading sent by the status line (POST) or returns the limits analysis (GET).
func (s *Server) handleLimits(w http.ResponseWriter, r *http.Request) {
	now := time.Now().Unix()
	if r.Method == http.MethodPost {
		var snap LimitSnapshot
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&snap); err != nil {
			http.Error(w, "JSON inválido", http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"ok": true}, RecordLimits(s.db, snap, now))
		return
	}
	v, err := LimitReport(s.db, now)
	writeJSON(w, v, err)
}
