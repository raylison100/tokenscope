package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// Install copies the binary to a per-user folder and registers it to start at login.
func Install(cfg config) error {
	if runtime.GOOS == "linux" && isWSL() {
		fmt.Println("Aviso: no Windows com WSL, prefira instalar a versão de Windows: ela lê os logs do Windows e de todas as distros WSL.")
	}
	dest, err := installBinary()
	if err != nil {
		return err
	}
	args := []string{"serve", "-addr", cfg.addr}
	switch runtime.GOOS {
	case "windows":
		err = installWindows(dest, args)
	case "darwin":
		err = installMac(dest, args)
	default:
		err = installLinux(dest, args)
	}
	if err != nil {
		return err
	}
	fmt.Printf("Instalado em %s\nPainel: http://%s\n\nPara o Claude Code analisar o próprio consumo, registre o MCP:\n  claude mcp add --scope user tokenscope -- \"%s\" mcp\n", dest, cfg.addr, dest)
	return nil
}

// Uninstall removes the login registration; the binary and the database stay.
func Uninstall() error {
	switch runtime.GOOS {
	case "windows":
		stopService(installedPath())
		return exec.Command("reg", "delete", `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, "/v", "tokenscope", "/f").Run()
	case "darwin":
		plist := filepath.Join(os.Getenv("HOME"), "Library", "LaunchAgents", "com.tokenscope.agent.plist")
		_ = exec.Command("launchctl", "unload", "-w", plist).Run()
		return os.Remove(plist)
	default:
		_ = exec.Command("systemctl", "--user", "disable", "--now", "tokenscope.service").Run()
		home, _ := os.UserHomeDir()
		return os.Remove(filepath.Join(home, ".config", "systemd", "user", "tokenscope.service"))
	}
}

// installedPath returns where install copies the binary for the current user.
func installedPath() string {
	name := "tokenscope"
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "tokenscope", name+".exe")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "bin", name)
}

func installBinary() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	dest := installedPath()
	if same, _ := filepath.Abs(self); same == dest {
		return dest, nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		stopService(dest)
		_ = os.Remove(dest + ".old")
		if err := os.Remove(dest); err != nil && !os.IsNotExist(err) {
			if err := os.Rename(dest, dest+".old"); err != nil {
				return "", fmt.Errorf("não consegui substituir %s: %w", dest, err)
			}
		}
	}
	in, err := os.Open(self)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return "", err
	}
	return dest, out.Close()
}

func installWindows(dest string, args []string) error {
	cmdline := fmt.Sprintf(`conhost.exe --headless "%s"`, dest)
	for _, a := range args {
		cmdline += " " + a
	}
	if err := exec.Command("reg", "add", `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`,
		"/v", "tokenscope", "/t", "REG_SZ", "/d", cmdline, "/f").Run(); err != nil {
		return fmt.Errorf("não consegui registrar a inicialização: %w", err)
	}
	return startDetached(exec.Command(dest, args...))
}

func installLinux(dest string, args []string) error {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".config", "systemd", "user")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	exe := dest
	for _, a := range args {
		exe += " " + a
	}
	unit := fmt.Sprintf(`[Unit]
Description=tokenscope - consumo de tokens do Claude Code

[Service]
ExecStart=%s
Restart=on-failure

[Install]
WantedBy=default.target
`, exe)
	if err := os.WriteFile(filepath.Join(dir, "tokenscope.service"), []byte(unit), 0o644); err != nil {
		return err
	}
	_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
	if err := exec.Command("systemctl", "--user", "enable", "--now", "tokenscope.service").Run(); err != nil {
		return fmt.Errorf("systemd de usuário indisponível; rode manualmente: %s (%w)", exe, err)
	}
	return nil
}

func installMac(dest string, args []string) error {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, "Library", "LaunchAgents")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	items := "<string>" + dest + "</string>"
	for _, a := range args {
		items += "<string>" + a + "</string>"
	}
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>com.tokenscope.agent</string>
<key>ProgramArguments</key><array>%s</array>
<key>RunAtLoad</key><true/>
<key>KeepAlive</key><true/>
</dict></plist>
`, items)
	path := filepath.Join(dir, "com.tokenscope.agent.plist")
	if err := os.WriteFile(path, []byte(plist), 0o644); err != nil {
		return err
	}
	return exec.Command("launchctl", "load", "-w", path).Run()
}

// stopService ends the background "serve" started from the installed binary, leaving MCP servers and other copies running.
func stopService(dest string) {
	script := `Get-CimInstance Win32_Process -Filter "Name='tokenscope.exe'" | ` +
		`Where-Object { $_.ProcessId -ne [int]$env:TS_SELF -and $_.ExecutablePath -eq $env:TS_DEST -and $_.CommandLine -match '\sserve(\s|$)' } | ` +
		`ForEach-Object { Stop-Process -Id $_.ProcessId -Force }`
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(), "TS_DEST="+dest, fmt.Sprintf("TS_SELF=%d", os.Getpid()))
	hideWindow(cmd)
	_ = cmd.Run()
}
