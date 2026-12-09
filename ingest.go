package main

import (
	"bufio"
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Usage struct {
	Input        int64
	Output       int64
	CacheWrite5m int64
	CacheWrite1h int64
	CacheRead    int64
}

type rawUsage struct {
	InputTokens              int64  `json:"input_tokens"`
	OutputTokens             int64  `json:"output_tokens"`
	CacheCreationInputTokens int64  `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int64  `json:"cache_read_input_tokens"`
	Speed                    string `json:"speed"`
	CacheCreation            *struct {
		Ephemeral5m int64 `json:"ephemeral_5m_input_tokens"`
		Ephemeral1h int64 `json:"ephemeral_1h_input_tokens"`
	} `json:"cache_creation"`
}

type rawBlock struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Text      string          `json:"text"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

type rawLine struct {
	Type             string `json:"type"`
	UUID             string `json:"uuid"`
	Timestamp        string `json:"timestamp"`
	SessionID        string `json:"sessionId"`
	Cwd              string `json:"cwd"`
	GitBranch        string `json:"gitBranch"`
	IsSidechain      bool   `json:"isSidechain"`
	IsMeta           bool   `json:"isMeta"`
	AttributionAgent string `json:"attributionAgent"`
	Entrypoint       string `json:"entrypoint"`
	Effort           string `json:"effort"`
	RequestID        string `json:"requestId"`
	CustomTitle      string `json:"customTitle"`
	Subtype          string `json:"subtype"`
	CompactMetadata  *struct {
		Trigger    string `json:"trigger"`
		PreTokens  int64  `json:"preTokens"`
		PostTokens int64  `json:"postTokens"`
	} `json:"compactMetadata"`
	Message *struct {
		ID      string          `json:"id"`
		Model   string          `json:"model"`
		Usage   *rawUsage       `json:"usage"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type Root struct {
	Label string `json:"label"`
	Path  string `json:"path"`
}

type Scanner struct {
	db      *sql.DB
	pricing *Pricing
	roots   []Root
	mu      sync.Mutex
}

type ScanStats struct {
	Files    int
	Changed  int
	Bytes    int64
	Messages int
	Duration time.Duration
}

var (
	markAssistant = []byte(`"type":"assistant"`)
	markUser      = []byte(`"type":"user"`)
	markTitle     = []byte(`"type":"custom-title"`)
	markCompact   = []byte(`"compact_boundary"`)
)

const backfillKey = "backfill_v2"

const commandsKey = "backfill_commands_v1"

var markShell = [][]byte{[]byte(`"name":"Bash"`), []byte(`"name":"PowerShell"`)}

const upsertTitle = `INSERT INTO titles(session_id, title) VALUES(?, ?) ON CONFLICT(session_id) DO UPDATE SET title = excluded.title`

// ScanAll reads every new line of every session file under the configured roots.
func (s *Scanner) ScanAll() (ScanStats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	start := time.Now()
	var st ScanStats
	known, err := s.loadOffsets()
	if err != nil {
		return st, err
	}
	backfill := !s.backfilled()
	commands := !s.metaSet(commandsKey)
	for _, r := range s.roots {
		_ = filepath.WalkDir(r.Path, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".jsonl") {
				return nil
			}
			st.Files++
			info, err := d.Info()
			if err != nil {
				return nil
			}
			off := known[path]
			if backfill && off > 0 {
				if err := s.backfill(r.Label, path, off); err != nil {
					log.Printf("erro relendo títulos e compactações de %s: %v", path, err)
				}
			}
			if commands && off > 0 {
				if err := s.backfillCommands(path, off); err != nil {
					log.Printf("erro relendo comandos de %s: %v", path, err)
				}
			}
			if info.Size() == off {
				return nil
			}
			if info.Size() < off {
				off = 0
			}
			n, read, err := s.ingestFile(r.Label, path, off)
			if err != nil {
				log.Printf("erro lendo %s: %v", path, err)
				return nil
			}
			st.Changed++
			st.Bytes += read
			st.Messages += n
			return nil
		})
	}
	if backfill {
		_, _ = s.db.Exec(`INSERT INTO meta(k, v) VALUES(?, '1') ON CONFLICT(k) DO NOTHING`, backfillKey)
	}
	if commands {
		_, _ = s.db.Exec(`INSERT INTO meta(k, v) VALUES(?, '1') ON CONFLICT(k) DO NOTHING`, commandsKey)
	}
	st.Duration = time.Since(start)
	_, _ = s.db.Exec(`INSERT INTO meta(k, v) VALUES('last_scan', ?) ON CONFLICT(k) DO UPDATE SET v = excluded.v`, time.Now().Format(time.RFC3339))
	return st, nil
}

func (s *Scanner) backfilled() bool {
	return s.metaSet(backfillKey)
}

// metaSet reports whether a one-time step recorded in meta already ran.
func (s *Scanner) metaSet(key string) bool {
	var v string
	return s.db.QueryRow(`SELECT v FROM meta WHERE k = ?`, key).Scan(&v) == nil
}

// backfillCommands records the shell command of the Bash and PowerShell calls read before commands were kept.
func (s *Scanner) backfillCommands(path string, limit int64) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	upd, err := tx.Prepare(`UPDATE tool_calls SET command = ? WHERE id = ? AND command = ''`)
	if err != nil {
		return err
	}
	defer upd.Close()
	br := bufio.NewReaderSize(io.LimitReader(f, limit), 1<<20)
	for {
		line, err := br.ReadBytes('\n')
		if bytes.Contains(line, markShell[0]) || bytes.Contains(line, markShell[1]) {
			var rl rawLine
			var blocks []rawBlock
			if json.Unmarshal(line, &rl) == nil && rl.Type == "assistant" && json.Unmarshal(rl.Message.Content, &blocks) == nil {
				for _, b := range blocks {
					if c := toolCommand(b.Name, b.Input); b.Type == "tool_use" && b.ID != "" && c != "" {
						if _, uerr := upd.Exec(c, b.ID); uerr != nil {
							return uerr
						}
					}
				}
			}
		}
		if err != nil {
			return tx.Commit()
		}
	}
}

// backfill stores the session titles and compactions in the part of a file read before they were kept.
func (s *Scanner) backfill(source, path string, limit int64) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	w, err := newWriter(tx, s.pricing, source)
	if err != nil {
		return err
	}
	defer w.close()
	br := bufio.NewReaderSize(io.LimitReader(f, limit), 1<<20)
	for {
		line, err := br.ReadBytes('\n')
		if bytes.Contains(line, markTitle) || bytes.Contains(line, markCompact) {
			var rl rawLine
			if json.Unmarshal(line, &rl) == nil && rl.Type != "assistant" && rl.Type != "user" {
				if _, herr := w.handle(&rl); herr != nil {
					return herr
				}
			}
		}
		if err != nil {
			return tx.Commit()
		}
	}
}

func (s *Scanner) loadOffsets() (map[string]int64, error) {
	rows, err := s.db.Query(`SELECT path, offset FROM files`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]int64{}
	for rows.Next() {
		var p string
		var o int64
		if err := rows.Scan(&p, &o); err != nil {
			return nil, err
		}
		m[p] = o
	}
	return m, rows.Err()
}

func (s *Scanner) ingestFile(source, path string, offset int64) (int, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return 0, 0, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	w, err := newWriter(tx, s.pricing, source)
	if err != nil {
		return 0, 0, err
	}
	defer w.close()

	br := bufio.NewReaderSize(f, 1<<20)
	pos := offset
	count := 0
	for {
		line, err := br.ReadBytes('\n')
		if err != nil {
			break
		}
		pos += int64(len(line))
		if !bytes.Contains(line, markAssistant) && !bytes.Contains(line, markUser) && !bytes.Contains(line, markTitle) && !bytes.Contains(line, markCompact) {
			continue
		}
		var rl rawLine
		if json.Unmarshal(line, &rl) != nil {
			continue
		}
		ok, err := w.handle(&rl)
		if err != nil {
			return 0, 0, err
		}
		if ok {
			count++
		}
	}
	if _, err := tx.Exec(`INSERT INTO files(path, offset, size) VALUES(?, ?, ?)
		ON CONFLICT(path) DO UPDATE SET offset = excluded.offset, size = excluded.size`, path, pos, pos); err != nil {
		return 0, 0, err
	}
	return count, pos - offset, tx.Commit()
}

type writer struct {
	pricing   *Pricing
	source    string
	msg       *sql.Stmt
	tool      *sql.Stmt
	result    *sql.Stmt
	session   *sql.Stmt
	title     *sql.Stmt
	compact   *sql.Stmt
	toolLimit int
}

func newWriter(tx *sql.Tx, p *Pricing, source string) (*writer, error) {
	w := &writer{pricing: p, source: source}
	var err error
	if w.msg, err = tx.Prepare(`INSERT INTO messages(key, source, session_id, project, branch, model, speed, sidechain, agent, entrypoint, effort,
		ts, day, hour, weekday, input, output, cw5, cw1h, cread, cost_in, cost_out, cost_cw, cost_cr, cost)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(key) DO UPDATE SET
			input = max(input, excluded.input), output = max(output, excluded.output),
			cw5 = max(cw5, excluded.cw5), cw1h = max(cw1h, excluded.cw1h), cread = max(cread, excluded.cread),
			cost_in = max(cost_in, excluded.cost_in), cost_out = max(cost_out, excluded.cost_out),
			cost_cw = max(cost_cw, excluded.cost_cw), cost_cr = max(cost_cr, excluded.cost_cr), cost = max(cost, excluded.cost)`); err != nil {
		return nil, err
	}
	if w.tool, err = tx.Prepare(`INSERT OR IGNORE INTO tool_calls(id, msg_key, source, session_id, project, day, tool, server, skill, sidechain, input_chars, command)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`); err != nil {
		return nil, err
	}
	if w.result, err = tx.Prepare(`UPDATE tool_calls SET result_chars = ?, is_error = ? WHERE id = ?`); err != nil {
		return nil, err
	}
	if w.session, err = tx.Prepare(`INSERT OR IGNORE INTO sessions(id, source, project, first_prompt) VALUES(?,?,?,?)`); err != nil {
		return nil, err
	}
	if w.title, err = tx.Prepare(upsertTitle); err != nil {
		return nil, err
	}
	if w.compact, err = tx.Prepare(`INSERT OR IGNORE INTO compactions(session_id, ts, source, project, day, kind, pre_tokens, post_tokens)
		VALUES(?, ?, ?, COALESCE((SELECT project FROM sessions WHERE id = ?), ?), ?, ?, ?, ?)`); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *writer) close() {
	w.msg.Close()
	w.tool.Close()
	w.result.Close()
	w.session.Close()
	w.title.Close()
	w.compact.Close()
}

// handle stores one parsed log line and reports whether it carried token usage.
func (w *writer) handle(rl *rawLine) (bool, error) {
	if rl.Type == "custom-title" {
		if t := strings.TrimSpace(rl.CustomTitle); t != "" && rl.SessionID != "" {
			_, err := w.title.Exec(rl.SessionID, t)
			return false, err
		}
		return false, nil
	}
	if rl.Type == "system" {
		return false, w.handleCompact(rl)
	}
	if rl.Message == nil {
		return false, nil
	}
	project := NormalizeProject(rl.Cwd)
	switch rl.Type {
	case "assistant":
		return w.handleAssistant(rl, project)
	case "user":
		return false, w.handleUser(rl, project)
	}
	return false, nil
}

// handleCompact stores one context compaction: when, why and the context size before and after.
func (w *writer) handleCompact(rl *rawLine) error {
	if rl.Subtype != "compact_boundary" || rl.SessionID == "" {
		return nil
	}
	ts, err := time.Parse(time.RFC3339Nano, rl.Timestamp)
	if err != nil {
		return nil
	}
	kind := "auto"
	var pre, post int64
	if m := rl.CompactMetadata; m != nil {
		if m.Trigger != "" {
			kind = m.Trigger
		}
		pre, post = m.PreTokens, m.PostTokens
	}
	_, err = w.compact.Exec(rl.SessionID, ts.Unix(), w.source, rl.SessionID, NormalizeProject(rl.Cwd),
		ts.Local().Format("2006-01-02"), kind, pre, post)
	return err
}

func (w *writer) handleAssistant(rl *rawLine, project string) (bool, error) {
	m := rl.Message
	if m.Usage == nil || m.Model == "" || strings.HasPrefix(m.Model, "<") {
		return false, nil
	}
	ts, err := time.Parse(time.RFC3339Nano, rl.Timestamp)
	if err != nil {
		return false, nil
	}
	lt := ts.Local()
	day := lt.Format("2006-01-02")
	key := m.ID
	if key == "" {
		key = rl.UUID
	}
	key += "|" + rl.RequestID
	u := toUsage(m.Usage)
	r := w.pricing.Rates(m.Model, m.Usage.Speed)
	cin := float64(u.Input) * r.In
	cout := float64(u.Output) * r.Out
	ccw := float64(u.CacheWrite5m)*r.CW5 + float64(u.CacheWrite1h)*r.CW1h
	ccr := float64(u.CacheRead) * r.CR
	side := 0
	if rl.IsSidechain {
		side = 1
	}
	if _, err := w.msg.Exec(key, w.source, rl.SessionID, project, rl.GitBranch, m.Model, m.Usage.Speed, side, rl.AttributionAgent,
		rl.Entrypoint, rl.Effort, ts.Unix(), day, lt.Hour(), int(lt.Weekday()),
		u.Input, u.Output, u.CacheWrite5m, u.CacheWrite1h, u.CacheRead, cin, cout, ccw, ccr, cin+cout+ccw+ccr); err != nil {
		return false, err
	}
	var blocks []rawBlock
	if json.Unmarshal(m.Content, &blocks) == nil {
		for _, b := range blocks {
			if b.Type != "tool_use" || b.ID == "" {
				continue
			}
			server, skill := toolDetail(b.Name, b.Input)
			if _, err := w.tool.Exec(b.ID, key, w.source, rl.SessionID, project, day, b.Name, server, skill, side, len(b.Input), toolCommand(b.Name, b.Input)); err != nil {
				return false, err
			}
		}
	}
	return true, nil
}

func (w *writer) handleUser(rl *rawLine, project string) error {
	c := rl.Message.Content
	if len(c) == 0 {
		return nil
	}
	if c[0] == '"' {
		var text string
		if json.Unmarshal(c, &text) == nil {
			return w.firstPrompt(rl, project, text)
		}
		return nil
	}
	var blocks []rawBlock
	if json.Unmarshal(c, &blocks) != nil {
		return nil
	}
	for _, b := range blocks {
		switch b.Type {
		case "tool_result":
			errFlag := 0
			if b.IsError {
				errFlag = 1
			}
			if _, err := w.result.Exec(resultChars(b.Content), errFlag, b.ToolUseID); err != nil {
				return err
			}
		case "text":
			if err := w.firstPrompt(rl, project, b.Text); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *writer) firstPrompt(rl *rawLine, project, text string) error {
	if rl.IsSidechain || rl.IsMeta || rl.SessionID == "" {
		return nil
	}
	t := strings.TrimSpace(text)
	if t == "" || strings.HasPrefix(t, "<") {
		return nil
	}
	if r := []rune(t); len(r) > 160 {
		t = string(r[:160]) + "..."
	}
	_, err := w.session.Exec(rl.SessionID, w.source, project, t)
	return err
}

func toUsage(r *rawUsage) Usage {
	u := Usage{Input: r.InputTokens, Output: r.OutputTokens, CacheRead: r.CacheReadInputTokens}
	if r.CacheCreation != nil && r.CacheCreation.Ephemeral5m+r.CacheCreation.Ephemeral1h > 0 {
		u.CacheWrite5m = r.CacheCreation.Ephemeral5m
		u.CacheWrite1h = r.CacheCreation.Ephemeral1h
	} else {
		u.CacheWrite5m = r.CacheCreationInputTokens
	}
	return u
}

// toolDetail extracts the MCP server of an mcp__ tool and the skill name of a Skill call.
func toolDetail(name string, input json.RawMessage) (string, string) {
	if strings.HasPrefix(name, "mcp__") {
		rest := strings.TrimPrefix(name, "mcp__")
		if i := strings.Index(rest, "__"); i > 0 {
			return rest[:i], ""
		}
		return rest, ""
	}
	if name == "Skill" {
		var in struct {
			Skill string `json:"skill"`
		}
		if json.Unmarshal(input, &in) == nil {
			return "", in.Skill
		}
	}
	return "", ""
}

// resultChars measures how much text a tool result put into the context, counting an image as 6000 characters.
func resultChars(c json.RawMessage) int {
	if len(c) == 0 {
		return 0
	}
	if c[0] == '"' {
		var s string
		if json.Unmarshal(c, &s) == nil {
			return len(s)
		}
		return len(c)
	}
	var blocks []rawBlock
	if json.Unmarshal(c, &blocks) != nil {
		return len(c)
	}
	n := 0
	for _, b := range blocks {
		switch b.Type {
		case "text":
			n += len(b.Text)
		case "image":
			n += 6000
		default:
			n += len(b.Content)
		}
	}
	return n
}

// NormalizeProject maps the same folder seen from Windows (UNC) and from WSL to one path.
func NormalizeProject(cwd string) string {
	s := strings.ReplaceAll(cwd, `\`, "/")
	lower := strings.ToLower(s)
	for _, pre := range []string{"//wsl.localhost/", "//wsl$/"} {
		if strings.HasPrefix(lower, pre) {
			rest := s[len(pre):]
			if i := strings.Index(rest, "/"); i >= 0 {
				s = rest[i:]
			} else {
				s = "/"
			}
			break
		}
	}
	if len(s) >= 6 && strings.HasPrefix(s, "/mnt/") && (len(s) == 6 || s[6] == '/') {
		s = strings.ToUpper(s[5:6]) + ":" + s[6:]
	}
	if len(s) > 1 {
		s = strings.TrimRight(s, "/")
	}
	if s == "" {
		return "(sem pasta)"
	}
	return s
}
