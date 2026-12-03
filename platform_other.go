//go:build !windows

// Lets the launcher build and run on Linux/Mac for testing.
package main

import (
	"os"
	"os/exec"
	"path/filepath"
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

// Only used for testing the setup flow: set AWB_INSTALL_ROOT to a folder.
func installPaths() (string, []string, bool) {
	root := os.Getenv("AWB_INSTALL_ROOT")
	if root == "" {
		return "", nil, false
	}
	return filepath.Join(root, "Programs", appName, appExeName),
		[]string{filepath.Join(root, "Desktop", appName+".lnk"), filepath.Join(root, "StartMenu", appName+".lnk")}, true
}

func itemIDList(string) []byte { return nil }
