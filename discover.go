package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf16"
)

// DiscoverRoots finds every Claude Code projects folder reachable from this machine, or only the extra ones when auto is false.
func DiscoverRoots(extra []string, auto bool) []Root {
	var roots []Root
	seen := map[string]bool{}
	add := func(label, path string) {
		clean := filepath.Clean(path)
		key := strings.ToLower(clean)
		if seen[key] {
			return
		}
		if st, err := os.Stat(clean); err != nil || !st.IsDir() {
			return
		}
		seen[key] = true
		roots = append(roots, Root{Label: label, Path: clean})
	}

	local := localLabel()
	if !auto {
		local = "-"
	}
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" && auto {
		add(local, filepath.Join(dir, "projects"))
	}
	if home, err := os.UserHomeDir(); err == nil && auto {
		add(local, filepath.Join(home, ".claude", "projects"))
	}

	switch {
	case !auto:
	case runtime.GOOS == "windows":
		for _, distro := range wslDistros() {
			base := `\\wsl.localhost\` + distro
			matches, _ := filepath.Glob(filepath.Join(base, "home", "*", ".claude", "projects"))
			matches = append(matches, filepath.Join(base, "root", ".claude", "projects"))
			for _, m := range matches {
				add("wsl:"+distro, m)
			}
		}
	case local == "wsl":
		matches, _ := filepath.Glob("/mnt/c/Users/*/.claude/projects")
		for _, m := range matches {
			add("windows", m)
		}
	}

	for _, e := range extra {
		label := "extra"
		path := e
		if i := strings.Index(e, "="); i > 0 && !strings.Contains(e[:i], string(filepath.Separator)) {
			label, path = e[:i], e[i+1:]
		}
		add(label, path)
	}
	return roots
}

func localLabel() string {
	switch runtime.GOOS {
	case "windows":
		return "windows"
	case "darwin":
		return "mac"
	case "linux":
		if isWSL() {
			return "wsl"
		}
		return "linux"
	}
	return runtime.GOOS
}

func isWSL() bool {
	data, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return false
	}
	s := strings.ToLower(string(data))
	return strings.Contains(s, "microsoft") || strings.Contains(s, "wsl")
}

// wslDistros lists the installed WSL distributions, skipping Docker's internal ones.
func wslDistros() []string {
	cmd := exec.Command("wsl.exe", "-l", "-q")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	text := decodeUTF16(out)
	var list []string
	for _, line := range strings.Split(text, "\n") {
		name := strings.TrimSpace(strings.Trim(line, "\x00\r"))
		if name == "" || strings.HasPrefix(strings.ToLower(name), "docker-desktop") {
			continue
		}
		list = append(list, name)
	}
	return list
}

func decodeUTF16(b []byte) string {
	if len(b) < 2 || b[1] != 0 {
		return string(b)
	}
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
	}
	return string(utf16.Decode(u))
}
