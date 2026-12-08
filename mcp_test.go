package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPProtocol(t *testing.T) {
	dir := t.TempDir()
	logDir := filepath.Join(dir, "projects", "app")
	_ = os.MkdirAll(logDir, 0o755)
	_ = os.WriteFile(filepath.Join(logDir, "s1.jsonl"), []byte(sample), 0o644)
	db, err := OpenStore(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	pricing, _ = LoadPricing("")
	sc := &Scanner{db: db, pricing: pricing, roots: []Root{{Label: "test", Path: filepath.Join(dir, "projects")}}}

	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"top_spenders","arguments":{"dimension":"project","days":0}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"session_detail","arguments":{"session_id":"s1"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"where_to_act","arguments":{"days":0}}}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	if err := RunMCP(sc, strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("esperava 5 respostas, vieram %d: %s", len(lines), out.String())
	}
	var list struct {
		Result struct {
			Tools []mcpTool `json:"tools"`
		} `json:"result"`
	}
	_ = json.Unmarshal([]byte(lines[1]), &list)
	if len(list.Result.Tools) != len(mcpTools) {
		t.Fatalf("tools/list incompleto: %s", lines[1])
	}
	if !strings.Contains(lines[2], "/home/ana/app") {
		t.Fatalf("ranking sem o projeto: %s", lines[2])
	}
	if strings.Contains(lines[3], `"isError":true`) {
		t.Fatalf("session_detail falhou com id curto: %s", lines[3])
	}
	if strings.Contains(lines[4], `"isError":true`) {
		t.Fatalf("where_to_act falhou: %s", lines[4])
	}
}
