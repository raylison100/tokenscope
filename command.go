package main

import (
	"encoding/json"
	"regexp"
	"strings"
)

var (
	commandWithSub = map[string]bool{"git": true, "docker": true, "docker-compose": true, "gh": true, "glab": true, "go": true,
		"npm": true, "pnpm": true, "yarn": true, "npx": true, "bun": true, "make": true, "kubectl": true, "aws": true, "gcloud": true,
		"az": true, "claude": true, "cargo": true, "composer": true, "terraform": true, "systemctl": true, "pip": true, "uv": true,
		"php": true, "python": true, "python3": true, "node": true, "dotnet": true, "helm": true, "brew": true, "apt": true}
	commandWrappers = map[string]bool{"sudo": true, "time": true, "env": true, "nohup": true, "nice": true, "exec": true,
		"command": true, "timeout": true, "xargs": true, "watch": true}
	commandSetup = map[string]bool{"cd": true, "pushd": true, "popd": true, "export": true, "set": true, "source": true,
		".": true, "true": true, "false": true, "unset": true, "set-location": true, "sl": true, "sleep": true, "wait": true,
		"for": true, "while": true, "until": true, "if": true, "case": true, "select": true, "done": true, "fi": true, "esac": true,
		"}": true, ")": true, "local": true, "read": true}
	commandKeywords = map[string]bool{"do": true, "then": true, "else": true, "elif": true, "!": true, "{": true, "(": true}
	commandShells   = map[string]bool{"bash": true, "sh": true, "zsh": true, "dash": true}
	envAssign       = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	subWord         = regexp.MustCompile(`^[a-z][a-z0-9:_-]*$`)
	durationWord    = regexp.MustCompile(`^[0-9.]+[smhd]?$`)
)

// toolCommand names the program a Bash or PowerShell call ran, empty for other tools.
func toolCommand(name string, input json.RawMessage) string {
	if name != "Bash" && name != "PowerShell" {
		return ""
	}
	var in struct {
		Command string `json:"command"`
	}
	if json.Unmarshal(input, &in) != nil {
		return ""
	}
	return commandLabel(in.Command, 0)
}

// commandLabel returns the main program of a shell command line, with the subcommand for tools such as git and docker.
func commandLabel(line string, depth int) string {
	first := ""
	for _, seg := range shellSegments(line) {
		words := shellWords(seg)
		for len(words) > 0 && (envAssign.MatchString(words[0]) || commandKeywords[words[0]]) {
			words = words[1:]
		}
		for len(words) > 0 && commandWrappers[programName(words[0])] {
			wrapper := programName(words[0])
			words = words[1:]
			for len(words) > 0 && (strings.HasPrefix(words[0], "-") || envAssign.MatchString(words[0]) || (wrapper == "timeout" && isDuration(words[0]))) {
				if wrapper == "sudo" && len(words) > 1 && (words[0] == "-u" || words[0] == "-g" || words[0] == "-C" || words[0] == "-p") {
					words = words[1:]
				}
				words = words[1:]
			}
		}
		if len(words) == 0 {
			continue
		}
		prog := programName(words[0])
		if depth < 3 {
			if inner := innerCommand(prog, words[1:]); inner != "" {
				if label := commandLabel(inner, depth+1); label != "" {
					return label
				}
			}
		}
		label := prog
		if commandWithSub[prog] {
			prevFlag := false
			for _, w := range words[1:] {
				if strings.HasPrefix(w, "-") {
					prevFlag = !strings.Contains(w, "=")
					continue
				}
				if subWord.MatchString(w) {
					label += " " + w
					break
				}
				if !prevFlag {
					break
				}
				prevFlag = false
			}
		}
		if len(label) > 40 {
			label = label[:40]
		}
		if commandSetup[strings.ToLower(prog)] {
			if first == "" {
				first = label
			}
			continue
		}
		return label
	}
	return first
}

// innerCommand returns the command a wrapper such as wsl, bash -c or powershell -Command runs, or an empty string.
func innerCommand(prog string, args []string) string {
	switch {
	case prog == "wsl":
		for i, a := range args {
			if a == "-e" || a == "--exec" || a == "--" {
				return strings.Join(quoteWords(args[i+1:]), " ")
			}
		}
		for i, a := range args {
			if a == "-d" || a == "--distribution" || a == "-u" || a == "--user" || a == "--cd" {
				continue
			}
			if i > 0 && (args[i-1] == "-d" || args[i-1] == "--distribution" || args[i-1] == "-u" || args[i-1] == "--user" || args[i-1] == "--cd") {
				continue
			}
			if !strings.HasPrefix(a, "-") {
				return strings.Join(quoteWords(args[i:]), " ")
			}
		}
	case commandShells[prog]:
		for i, a := range args {
			if strings.HasPrefix(a, "-") && strings.Contains(a, "c") && !strings.HasPrefix(a, "--") && i+1 < len(args) {
				return args[i+1]
			}
		}
	case strings.EqualFold(prog, "powershell") || strings.EqualFold(prog, "pwsh"):
		for i, a := range args {
			if (strings.EqualFold(a, "-Command") || strings.EqualFold(a, "-c")) && i+1 < len(args) {
				return strings.Join(args[i+1:], " ")
			}
		}
	}
	return ""
}

// quoteWords quotes the words that contain spaces so they survive another split.
func quoteWords(words []string) []string {
	out := make([]string, len(words))
	for i, w := range words {
		if strings.ContainsAny(w, " \t\n&|;") {
			out[i] = "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
		} else {
			out[i] = w
		}
	}
	return out
}

// programName strips the directory, the quotes and the .exe suffix from a program word.
func programName(w string) string {
	w = strings.Trim(w, `"'`)
	if i := strings.LastIndexAny(w, `/\`); i >= 0 {
		w = w[i+1:]
	}
	w = strings.TrimSuffix(strings.TrimSuffix(w, ".exe"), ".EXE")
	if strings.Contains(w, "-") && w != strings.ToLower(w) {
		return strings.ToLower(w)
	}
	return w
}

// isDuration reports whether w looks like a timeout duration such as 30 or 5s.
func isDuration(w string) bool {
	return durationWord.MatchString(w)
}

// shellSegments splits a command line on unquoted &&, ||, ;, | and newlines.
func shellSegments(line string) []string {
	var segs []string
	var cur strings.Builder
	var quote byte
	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			segs = append(segs, s)
		}
		cur.Reset()
	}
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote != 0:
			if c == '\\' && quote == '"' && i+1 < len(line) {
				cur.WriteByte(c)
				i++
				cur.WriteByte(line[i])
				continue
			}
			if c == quote {
				quote = 0
			}
			cur.WriteByte(c)
		case c == '\'' || c == '"':
			quote = c
			cur.WriteByte(c)
		case c == ';' || c == '\n' || c == '|' || c == '&':
			if c == '&' && (i+1 >= len(line) || line[i+1] != '&') {
				if i > 0 && (line[i-1] == '>' || line[i-1] == '<') || i+1 < len(line) && line[i+1] == '>' {
					cur.WriteByte(c)
					continue
				}
			}
			flush()
			if (c == '&' || c == '|') && i+1 < len(line) && line[i+1] == c {
				i++
			}
		default:
			cur.WriteByte(c)
		}
	}
	flush()
	return segs
}

// shellWords splits a segment into words, removing the quotes around each one.
func shellWords(seg string) []string {
	var words []string
	var cur strings.Builder
	var quote byte
	in := false
	for i := 0; i < len(seg); i++ {
		c := seg[i]
		switch {
		case quote != 0:
			if c == '\\' && quote == '"' && i+1 < len(seg) {
				i++
				cur.WriteByte(seg[i])
				continue
			}
			if c == quote {
				quote = 0
				continue
			}
			cur.WriteByte(c)
		case c == '\'' || c == '"':
			quote = c
			in = true
		case c == ' ' || c == '\t' || c == '\r':
			if in {
				words = append(words, cur.String())
				cur.Reset()
				in = false
			}
		default:
			cur.WriteByte(c)
			in = true
		}
	}
	if in {
		words = append(words, cur.String())
	}
	return words
}
