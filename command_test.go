package main

import "testing"

func TestCommandLabel(t *testing.T) {
	cases := map[string]string{
		"git status":                                     "git status",
		"cd ~/x && git log --oneline -5":                 "git log",
		"git -C /repo diff --stat":                       "git diff",
		"FOO=1 BAR=2 go test ./...":                      "go test",
		"sudo -u www docker compose up -d":               "docker compose",
		"timeout 30 curl -s http://x":                    "curl",
		"/usr/bin/grep -rn foo . | head -20":             "grep",
		`wsl -d Ubuntu -e bash -lc "cd ~/p && make up"`:  "make up",
		`wsl -d Ubuntu -e bash -lc 'tr -d x < a | bash'`: "tr",
		`bash -c "npm run build 2>&1 | tail"`:            "npm run",
		`powershell -Command "Get-ChildItem C:\x"`:       "get-childitem",
		"Get-Content a.txt -Tail 5":                      "get-content",
		"cd /tmp":                                        "cd",
		"ls -la; cat x":                                  "ls",
		"echo hi > out 2>&1":                             "echo",
		`C:\tools\node.exe --check x.js`:                 "node",
		"python3 -m pytest -q":                           "python3 pytest",
		"php artisan migrate":                            "php artisan",
		"for f in a b; do grep -n x $f; done":            "grep",
		"if [ -f x ]; then cat x; fi":                    "cat",
		"sleep 600; echo pronto":                         "echo",
		"while read l; do git show $l; done":             "git show",
		"":                                               "",
	}
	for in, want := range cases {
		if got := commandLabel(in, 0); got != want {
			t.Errorf("commandLabel(%q) = %q, quero %q", in, got, want)
		}
	}
}

func TestToolCommand(t *testing.T) {
	if got := toolCommand("Bash", []byte(`{"command":"git push origin main","description":"x"}`)); got != "git push" {
		t.Errorf("Bash: %q", got)
	}
	if got := toolCommand("Read", []byte(`{"command":"git push"}`)); got != "" {
		t.Errorf("Read: %q", got)
	}
}
