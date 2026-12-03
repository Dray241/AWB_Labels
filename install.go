package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

// First-run setup: copy the app to a fixed spot on this computer and add
// "AWB Label Maker" shortcuts to the Desktop and Start menu, so nobody has to
// hunt for the file they downloaded. The downloaded file is left where it is,
// so any pin or shortcut that points at it keeps working (it just hands off to
// the installed copy).

const (
	appName      = "AWB Label Maker"
	appExeName   = "AWB Label Maker.exe"
	shortcutDesc = "Make AWB barcode label sheets"
)

var justInstalled atomic.Bool

// installIfNeeded copies the running exe into place and relaunches it from
// there. It returns true if this process should exit.
func installIfNeeded(exe string, args []string) bool {
	dest, links, ok := installPaths()
	if !ok || exe == "" || samePath(exe, dest) {
		return false
	}
	if err := copyInto(exe, dest); err != nil {
		return false // keep running from where we are
	}
	ensureShortcuts(dest, links)
	next := append([]string{}, args...)
	next = append(next, "--installed")
	return startDetached(dest, next...) == nil
}

// ensureShortcuts adds the Desktop and Start menu shortcuts if they're
// missing (or are the broken ones from v1.3.0).
func ensureShortcuts(target string, links []string) {
	for _, l := range links {
		if needsShortcut(l) {
			writeShortcut(l, target, shortcutDesc)
		}
	}
}

// ensureInstalledShortcuts runs on every start of the installed copy.
func ensureInstalledShortcuts(exe string) {
	dest, links, ok := installPaths()
	if ok && samePath(exe, dest) {
		ensureShortcuts(dest, links)
	}
}

func copyInto(src, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dest + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	// Fails if the installed copy is open right now; that's fine.
	if err := os.Rename(tmp, dest); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func samePath(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if strings.EqualFold(ca, cb) {
		return true
	}
	sa, err1 := os.Stat(ca)
	sb, err2 := os.Stat(cb)
	return err1 == nil && err2 == nil && os.SameFile(sa, sb)
}
