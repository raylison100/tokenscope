//go:build !windows

package main

import "os/exec"

func hideWindow(cmd *exec.Cmd) {}

// startDetached starts cmd without waiting for it.
func startDetached(cmd *exec.Cmd) error { return cmd.Start() }
