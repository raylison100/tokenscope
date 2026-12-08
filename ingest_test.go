package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeProject(t *testing.T) {
	cases := map[string]string{
		`\\wsl.localhost\Ubuntu\home\ana\Projects\app`: "/home/ana/Projects/app",
		`\\wsl$\Ubuntu\home\ana\app\`:                  "/home/ana/app",
		"/home/ana/Projects/app":                       "/home/ana/Projects/app",
		"/mnt/c/Users/ana/code":                        "C:/Users/ana/code",
		`C:\Users\ana\code`:                            "C:/Users/ana/code",
		"":                                             "(sem pasta)",
	}
	for in, want := range cases {
		if got := NormalizeProject(in); got != want {
			t.Errorf("NormalizeProject(%q) = %q, quero %q", in, got, want)
		}
	}
}

func TestPricingLookup(t *testing.T) {
	p, _ := LoadPricing("")
	if pr, ok := p.Lookup("claude-haiku-4-5-20251001"); !ok || pr.Input != 1 {
		t.Fatalf("modelo com data não resolvido: %+v %v", pr, ok)
	}
	if _, ok := p.Lookup("modelo-desconhecido"); ok {
		t.Fatal("modelo desconhecido não deveria ter preço")
	}
	r := p.Rates("claude-opus-5-5", "fast")
	if d := r.Out*1_000_000 - 40; d > 1e-9 || d < -1e-9 {
		t.Fatalf("modo rápido deveria dobrar a saída: %v", r.Out)
	}
}

const sample = `{"type":"user","sessionId":"s1","cwd":"/home/ana/app","timestamp":"2026-12-01T10:00:00Z","message":{"role":"user","content":"Corrige o login"}}
{"type":"assistant","sessionId":"s1","cwd":"/home/ana/app","timestamp":"2026-12-01T10:00:05Z","requestId":"r1","message":{"id":"m1","model":"claude-opus-5-5","usage":{"input_tokens":10,"output_tokens":5,"cache_read_input_tokens":1000,"cache_creation_input_tokens":200},"content":[{"type":"thinking","thinking":""}]}}
{"type":"assistant","sessionId":"s1","cwd":"/home/ana/app","timestamp":"2026-12-01T10:00:06Z","requestId":"r1","message":{"id":"m1","model":"claude-opus-5-5","usage":{"input_tokens":10,"output_tokens":50,"cache_read_input_tokens":1000,"cache_creation_input_tokens":200},"content":[{"type":"tool_use","id":"t1","name":"mcp__plugin_x_kanzy__get_card","input":{}}]}}
{"type":"user","sessionId":"s1","cwd":"/home/ana/app","timestamp":"2026-12-01T10:00:07Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"12345678"}]}}
{"type":"custom-title","customTitle":"Login quebrado","sessionId":"s1"}
{"type":"custom-title","customTitle":"Login quebrado no celular","sessionId":"s1"}
{"type":"system","subtype":"compact_boundary","sessionId":"s1","cwd":"/home/ana/app","timestamp":"2026-12-01T10:00:30Z","compactMetadata":{"trigger":"auto","preTokens":368916,"postTokens":44543}}
`

func TestIngestDeduplicatesAndIsIncremental(t *testing.T) {
	dir := t.TempDir()
	logDir := filepath.Join(dir, "projects", "app")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	logFile := filepath.Join(logDir, "s1.jsonl")
	if err := os.WriteFile(logFile, []byte(sample+`{"type":"assistant","partial`), 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := OpenStore(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p, _ := LoadPricing("")
	sc := &Scanner{db: db, pricing: p, roots: []Root{{Label: "test", Path: filepath.Join(dir, "projects")}}}
	if _, err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}

	var n, out, cw int64
	if err := db.QueryRow(`SELECT COUNT(*), SUM(output), SUM(cw5) FROM messages`).Scan(&n, &out, &cw); err != nil {
		t.Fatal(err)
	}
	if n != 1 || out != 50 || cw != 200 {
		t.Fatalf("esperava 1 resposta com 50 de saída e 200 de escrita, veio n=%d out=%d cw=%d", n, out, cw)
	}
	var server string
	var chars int
	if err := db.QueryRow(`SELECT server, result_chars FROM tool_calls WHERE id = 't1'`).Scan(&server, &chars); err != nil {
		t.Fatal(err)
	}
	if server != "plugin_x_kanzy" || chars != 8 {
		t.Fatalf("ferramenta errada: server=%q chars=%d", server, chars)
	}
	var prompt string
	if err := db.QueryRow(`SELECT first_prompt FROM sessions WHERE id = 's1'`).Scan(&prompt); err != nil || prompt != "Corrige o login" {
		t.Fatalf("primeiro pedido errado: %q %v", prompt, err)
	}
	var title string
	if err := db.QueryRow(`SELECT title FROM titles WHERE session_id = 's1'`).Scan(&title); err != nil || title != "Login quebrado no celular" {
		t.Fatalf("título da sessão errado: %q %v", title, err)
	}
	var kind, project string
	var pre, post int64
	if err := db.QueryRow(`SELECT kind, project, pre_tokens, post_tokens FROM compactions WHERE session_id = 's1'`).Scan(&kind, &project, &pre, &post); err != nil ||
		kind != "auto" || project != "/home/ana/app" || pre != 368916 || post != 44543 {
		t.Fatalf("compactação errada: %q %q %d %d %v", kind, project, pre, post, err)
	}
	if _, err := db.Exec(`DELETE FROM titles; DELETE FROM compactions; DELETE FROM meta WHERE k = 'backfill_v2'`); err != nil {
		t.Fatal(err)
	}
	if _, err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	var nc int
	if err := db.QueryRow(`SELECT title, (SELECT COUNT(*) FROM compactions) FROM titles WHERE session_id = 's1'`).Scan(&title, &nc); err != nil || title != "Login quebrado no celular" || nc != 1 {
		t.Fatalf("títulos e compactações de arquivos já lidos não foram recuperados: %q %d %v", title, nc, err)
	}

	f, _ := os.OpenFile(logFile, os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f.WriteString(`":1}` + "\n" + `{"type":"assistant","sessionId":"s1","cwd":"/home/ana/app","timestamp":"2026-12-01T10:01:00Z","requestId":"r2","message":{"id":"m2","model":"claude-opus-5-5","usage":{"input_tokens":1,"output_tokens":7},"content":[]}}` + "\n")
	f.Close()
	if _, err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*), SUM(output) FROM messages`).Scan(&n, &out); err != nil {
		t.Fatal(err)
	}
	if n != 2 || out != 57 {
		t.Fatalf("leitura incremental falhou: n=%d out=%d", n, out)
	}
}
