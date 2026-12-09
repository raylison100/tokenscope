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

func TestOlderVersion(t *testing.T) {
	cases := []struct {
		running, mine string
		want          bool
	}{
		{"", "0.4.1", true},
		{"0.3.6", "0.4.1", true},
		{"0.3.14", "0.4.1", true},
		{"0.4.1", "0.4.1", false},
		{"0.4.2", "0.4.1", false},
		{"0.10.0", "0.9.9", false},
		{"v0.4.1", "v0.4.2", true},
		{"v0.4.2", "0.4.2", false},
	}
	for _, c := range cases {
		if got := olderVersion(c.running, c.mine); got != c.want {
			t.Errorf("olderVersion(%q, %q) = %v", c.running, c.mine, got)
		}
	}
}
