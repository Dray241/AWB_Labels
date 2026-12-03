//go:build !windows

// Lets the launcher build and run on Linux/Mac for testing.
package main

import (
	"os/exec"
	"syscall"
)

func openBrowser(url string) { exec.Command("xdg-open", url).Run() }

func startDetached(exe string, args ...string) error {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start()
}

func isExecutableHeader(b []byte) bool {
	return len(b) >= 2 && ((b[0] == 'M' && b[1] == 'Z') || (b[0] == 0x7f && b[1] == 'E'))
}
