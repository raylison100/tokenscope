package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS messages (
	key TEXT PRIMARY KEY,
	source TEXT NOT NULL,
	session_id TEXT NOT NULL,
	project TEXT NOT NULL,
	branch TEXT NOT NULL DEFAULT '',
	model TEXT NOT NULL,
	speed TEXT NOT NULL DEFAULT '',
	sidechain INTEGER NOT NULL DEFAULT 0,
	agent TEXT NOT NULL DEFAULT '',
	entrypoint TEXT NOT NULL DEFAULT '',
	effort TEXT NOT NULL DEFAULT '',
	ts INTEGER NOT NULL,
	day TEXT NOT NULL,
	hour INTEGER NOT NULL,
	weekday INTEGER NOT NULL,
	input INTEGER NOT NULL DEFAULT 0,
	output INTEGER NOT NULL DEFAULT 0,
	cw5 INTEGER NOT NULL DEFAULT 0,
	cw1h INTEGER NOT NULL DEFAULT 0,
	cread INTEGER NOT NULL DEFAULT 0,
	cost_in REAL NOT NULL DEFAULT 0,
	cost_out REAL NOT NULL DEFAULT 0,
	cost_cw REAL NOT NULL DEFAULT 0,
	cost_cr REAL NOT NULL DEFAULT 0,
	cost REAL NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_messages_day ON messages(day);
CREATE INDEX IF NOT EXISTS idx_messages_session ON messages(session_id);
CREATE INDEX IF NOT EXISTS idx_messages_project ON messages(project);

CREATE TABLE IF NOT EXISTS tool_calls (
	id TEXT PRIMARY KEY,
	msg_key TEXT NOT NULL,
	source TEXT NOT NULL,
	session_id TEXT NOT NULL,
	project TEXT NOT NULL,
	day TEXT NOT NULL,
	tool TEXT NOT NULL,
	server TEXT NOT NULL DEFAULT '',
	skill TEXT NOT NULL DEFAULT '',
	sidechain INTEGER NOT NULL DEFAULT 0,
	input_chars INTEGER NOT NULL DEFAULT 0,
	result_chars INTEGER NOT NULL DEFAULT 0,
	is_error INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_tools_day ON tool_calls(day);
CREATE INDEX IF NOT EXISTS idx_tools_msg ON tool_calls(msg_key);
CREATE INDEX IF NOT EXISTS idx_tools_session ON tool_calls(session_id);

CREATE TABLE IF NOT EXISTS sessions (
	id TEXT PRIMARY KEY,
	source TEXT NOT NULL,
	project TEXT NOT NULL,
	first_prompt TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS titles (
	session_id TEXT PRIMARY KEY,
	title TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS compactions (
	session_id TEXT NOT NULL,
	ts INTEGER NOT NULL,
	source TEXT NOT NULL,
	project TEXT NOT NULL,
	day TEXT NOT NULL,
	kind TEXT NOT NULL DEFAULT '',
	pre_tokens INTEGER NOT NULL DEFAULT 0,
	post_tokens INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (session_id, ts)
);
CREATE INDEX IF NOT EXISTS idx_compactions_day ON compactions(day);

CREATE TABLE IF NOT EXISTS files (
	path TEXT PRIMARY KEY,
	offset INTEGER NOT NULL,
	size INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS limits (
	ts INTEGER PRIMARY KEY,
	five_pct REAL,
	five_reset INTEGER,
	week_pct REAL,
	week_reset INTEGER
);

CREATE TABLE IF NOT EXISTS meta (
	k TEXT PRIMARY KEY,
	v TEXT NOT NULL
);
`

// DefaultDataDir returns the per-user directory where the database and price overrides live.
func DefaultDataDir() string {
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "tokenscope")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".tokenscope")
}

// OpenStore opens (and creates if needed) the SQLite database.
func OpenStore(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(10000)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	if _, err := db.Exec(schema); err != nil {
		return nil, err
	}
	if _, err := db.Exec(`ALTER TABLE tool_calls ADD COLUMN command TEXT NOT NULL DEFAULT ''`); err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return nil, err
	}
	return db, nil
}

// Reprice recomputes the stored costs of every message with the current price table.
func Reprice(db *sql.DB, p *Pricing) error {
	rows, err := db.Query(`SELECT DISTINCT model, speed FROM messages`)
	if err != nil {
		return err
	}
	type ms struct{ model, speed string }
	var list []ms
	for rows.Next() {
		var m ms
		if err := rows.Scan(&m.model, &m.speed); err != nil {
			rows.Close()
			return err
		}
		list = append(list, m)
	}
	rows.Close()
	for _, m := range list {
		r := p.Rates(m.model, m.speed)
		_, err := db.Exec(`UPDATE messages SET
			cost_in = input * ?, cost_out = output * ?, cost_cw = cw5 * ? + cw1h * ?, cost_cr = cread * ?,
			cost = input * ? + output * ? + cw5 * ? + cw1h * ? + cread * ?
			WHERE model = ? AND speed = ?`,
			r.In, r.Out, r.CW5, r.CW1h, r.CR,
			r.In, r.Out, r.CW5, r.CW1h, r.CR,
			m.model, m.speed)
		if err != nil {
			return err
		}
	}
	return nil
}
