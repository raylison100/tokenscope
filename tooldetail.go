package main

import (
	"database/sql"
	"fmt"
)

// ToolDetail explains where one tool, MCP server or skill put tokens into the context: by day, session, project, command and largest call.
func ToolDetail(db *sql.DB, q Query, kind, name string) (map[string]any, error) {
	col, ok := map[string]string{"tool": "tool", "server": "server", "skill": "skill", "command": "command"}[kind]
	if !ok || name == "" {
		return nil, fmt.Errorf("informe o tipo (tool, server, skill ou command) e o nome")
	}
	w, args := q.where()
	where := col + ` = ? AND ` + w
	args = append([]any{name}, args...)
	queries := []struct{ key, sql string }{
		{"summary", `SELECT COUNT(*) AS calls, COALESCE(SUM(result_chars), 0) AS result_chars, COALESCE(SUM(is_error), 0) AS errors,
			COUNT(DISTINCT session_id) AS sessions, COALESCE(MAX(result_chars), 0) AS largest_chars, COUNT(DISTINCT day) AS days
			FROM tool_calls WHERE ` + where},
		{"daily", `SELECT day, COUNT(*) AS calls, SUM(result_chars) AS result_chars FROM tool_calls WHERE ` + where + ` GROUP BY day ORDER BY day`},
		{"commands", `SELECT command, COUNT(*) AS calls, SUM(result_chars) AS result_chars, SUM(is_error) AS errors
			FROM tool_calls WHERE command <> '' AND ` + where + ` GROUP BY command ORDER BY result_chars DESC LIMIT 25`},
		{"tools", `SELECT tool, COUNT(*) AS calls, SUM(result_chars) AS result_chars, SUM(is_error) AS errors
			FROM tool_calls WHERE ` + where + ` GROUP BY tool ORDER BY result_chars DESC LIMIT 25`},
		{"projects", `SELECT project, COUNT(*) AS calls, SUM(result_chars) AS result_chars
			FROM tool_calls WHERE ` + where + ` GROUP BY project ORDER BY result_chars DESC LIMIT 10`},
		{"sessions", `SELECT t.session_id, t.project, COUNT(*) AS calls, SUM(t.result_chars) AS result_chars, SUM(t.is_error) AS errors,
			COALESCE((SELECT title FROM titles WHERE session_id = t.session_id), s.first_prompt, '') AS prompt
			FROM (SELECT * FROM tool_calls WHERE ` + where + `) t LEFT JOIN sessions s ON s.id = t.session_id
			GROUP BY t.session_id ORDER BY result_chars DESC LIMIT 10`},
		{"largest", `SELECT t.day, t.session_id, t.tool, t.command, t.result_chars, t.is_error,
			COALESCE((SELECT title FROM titles WHERE session_id = t.session_id), s.first_prompt, '') AS prompt
			FROM (SELECT * FROM tool_calls WHERE ` + where + ` ORDER BY result_chars DESC LIMIT 10) t LEFT JOIN sessions s ON s.id = t.session_id
			ORDER BY t.result_chars DESC`},
	}
	res := map[string]any{"kind": kind, "name": name}
	for _, qq := range queries {
		v, err := Rows(db, qq.sql, args...)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", qq.key, err)
		}
		res[qq.key] = v
	}
	return res, nil
}
