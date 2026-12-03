package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

// First-run setup: copy the app to a fixed spot on this computer and add
// "AWB Label Maker" shortcuts to the Desktop and Start menu, so nobody has to
// hunt for the file they downloaded.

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
	for _, l := range links {
		writeShortcut(l, dest, shortcutDesc)
	}
	next := append([]string{}, args...)
	next = append(next, "--remove-original", exe, "--installed")
	return startDetached(dest, next...) == nil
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

// removeOriginal deletes the downloaded copy once it's been installed, but
// only if it's identical to this one and sits in the user's own folders
// (never a shared drive).
func removeOriginal(orig, self string) {
	if orig == "" || samePath(orig, self) || !inPersonalFolder(orig) {
		return
	}
	for i := 0; i < 30; i++ {
		time.Sleep(500 * time.Millisecond)
		if !sameContents(orig, self) {
			return
		}
		if os.Remove(orig) == nil {
			break
		}
	}
	os.Remove(orig + ".old")
	os.Remove(orig + ".new")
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

func sameContents(a, b string) bool {
	x, err := os.ReadFile(a)
	if err != nil {
		return false
	}
	y, err := os.ReadFile(b)
	return err == nil && bytes.Equal(x, y)
}

func inPersonalFolder(p string) bool {
	p = strings.ToLower(filepath.Clean(p))
	for _, root := range []string{os.Getenv("USERPROFILE"), os.Getenv("HOME"), os.TempDir()} {
		if root == "" {
			continue
		}
		r := strings.ToLower(filepath.Clean(root)) + string(filepath.Separator)
		if strings.HasPrefix(p, r) {
			return true
		}
	}
	return false
}
