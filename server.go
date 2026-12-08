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
	mux.HandleFunc("/api/session", s.handleSession)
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

func queryFromRequest(r *http.Request) Query {
	v := r.URL.Query()
	return Query{From: v.Get("from"), To: v.Get("to"), Source: v.Get("source"), Project: v.Get("project")}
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
	if res["projects"], err = Rows(s.db, `SELECT project, SUM(cost) AS cost FROM messages GROUP BY project ORDER BY cost DESC`); err != nil {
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
