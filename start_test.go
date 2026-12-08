package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestStatuslineWithoutService(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader(`{"cost":{"total_cost_usd":3.2},"context_window":{"used_percentage":45.3}}`)
	if err := runStatusline(config{addr: "127.0.0.1:1"}, in, &out); err != nil {
		t.Fatal(err)
	}
	want := "tokenscope · sessão US$ 3,20 · contexto 45%\n"
	if out.String() != want {
		t.Fatalf("got %q, want %q", out.String(), want)
	}
}
