// AWB Label Maker launcher.
//
// Serves the label page from inside the .exe on this computer only
// (127.0.0.1), opens it in the default browser, and handles in-app updates
// from the GitHub releases of the repo below.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	repo          = "Dray241/AWB_Labels"
	preferredPort = 48960
	idleTimeout   = 15 * time.Minute
)

// Set at build time: -ldflags "-X main.version=1.1.0"
var version = "0.0.0-dev"

//go:embed page
var pageFiles embed.FS

var apiBase = "https://api.github.com"

type release struct {
	Version  string `json:"version"`
	Name     string `json:"name"`
	Notes    string `json:"notes"`
	URL      string `json:"url"`
	assetURL string
	size     int64
}

var (
	lastSeen atomic.Int64
	checkMu  sync.Mutex
	cached   *release
	cachedAt time.Time
	updating atomic.Bool
	client   = &http.Client{Timeout: 2 * time.Minute}
)

func main() {
	if v := os.Getenv("AWB_API"); v != "" { // used only for testing
		apiBase = v
	}
	port, noOpen := preferredPort, false
	explicitPort := false
	original := ""
	args := os.Args[1:]
	var passArgs []string // flags worth keeping if we relaunch from the installed copy
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--remove-original":
			if i+1 < len(args) {
				original = args[i+1]
				i++
			}
			continue
		case "--installed":
			justInstalled.Store(true)
			continue
		case "--port":
			if i+1 < len(args) {
				if p, err := strconv.Atoi(args[i+1]); err == nil {
					port, explicitPort = p, true
					passArgs = append(passArgs, "--port", args[i+1])
				}
				i++
			}
		case "--no-open":
			noOpen = true
			passArgs = append(passArgs, "--no-open")
		}
	}

	exe, _ := os.Executable()
	if installIfNeeded(exe, passArgs) {
		return
	}
	go cleanupOld(exe)
	go removeOriginal(original, exe)

	ln, err := listen(port, explicitPort)
	if err != nil {
		// Already running? Then just bring up the page from that copy.
		if isOurs(preferredPort) {
			openBrowser(fmt.Sprintf("http://127.0.0.1:%d/", preferredPort))
			return
		}
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return
		}
	}
	addr := fmt.Sprintf("http://127.0.0.1:%d/", ln.Addr().(*net.TCPAddr).Port)

	sub, _ := fs.Sub(pageFiles, "page")
	mux := http.NewServeMux()
	files := http.FileServer(http.FS(sub))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		touch()
		w.Header().Set("Cache-Control", "no-store")
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("/api/version", func(w http.ResponseWriter, r *http.Request) {
		touch()
		writeJSON(w, 200, map[string]any{"app": "awb-label-maker", "version": version})
	})
	mux.HandleFunc("/api/check", handleCheck)
	mux.HandleFunc("/api/update", func(w http.ResponseWriter, r *http.Request) {
		handleUpdate(w, r, exe, ln)
	})

	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	touch()
	go func() {
		for range time.Tick(30 * time.Second) {
			if !updating.Load() && time.Since(time.Unix(lastSeen.Load(), 0)) > idleTimeout {
				os.Exit(0)
			}
		}
	}()
	if !noOpen {
		go openBrowser(addr)
	}
	srv.Serve(ln)
	// Serve returns when the listener closes for an update; keep the process
	// alive until the update goroutine relaunches and exits.
	select {}
}

func touch() { lastSeen.Store(time.Now().Unix()) }

func listen(port int, retry bool) (net.Listener, error) {
	tries := 1
	if retry {
		tries = 100 // the old copy may still be letting go of the port
	}
	var err error
	for i := 0; i < tries; i++ {
		var ln net.Listener
		if ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
			return ln, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil, err
}

func isOurs(port int) bool {
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/api/version", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var v struct{ App string }
	return json.NewDecoder(resp.Body).Decode(&v) == nil && v.App == "awb-label-maker"
}

func cleanupOld(exe string) {
	if exe == "" {
		return
	}
	for i := 0; i < 20; i++ {
		if err := os.Remove(exe + ".old"); err == nil || errors.Is(err, os.ErrNotExist) {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	os.Remove(exe + ".new")
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// ---- update check ----

func latestRelease(force bool) (*release, error) {
	checkMu.Lock()
	defer checkMu.Unlock()
	if !force && cached != nil && time.Since(cachedAt) < 10*time.Minute {
		return cached, nil
	}
	req, _ := http.NewRequest("GET", apiBase+"/repos/"+repo+"/releases/latest", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "awb-label-maker/"+version)
	c := &http.Client{Timeout: 15 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("github returned %s", resp.Status)
	}
	var gh struct {
		TagName string `json:"tag_name"`
		Name    string `json:"name"`
		Body    string `json:"body"`
		HTMLURL string `json:"html_url"`
		Assets  []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
			Size int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&gh); err != nil {
		return nil, err
	}
	rel := &release{Version: strings.TrimPrefix(strings.TrimPrefix(gh.TagName, "v"), "V"),
		Name: gh.Name, Notes: gh.Body, URL: gh.HTMLURL}
	for _, a := range gh.Assets {
		if strings.HasSuffix(strings.ToLower(a.Name), ".exe") {
			rel.assetURL, rel.size = a.URL, a.Size
			break
		}
	}
	cached, cachedAt = rel, time.Now()
	return rel, nil
}

func handleCheck(w http.ResponseWriter, r *http.Request) {
	touch()
	welcome := justInstalled.Swap(false)
	rel, err := latestRelease(false)
	if err != nil {
		writeJSON(w, 200, map[string]any{"current": version, "update": false, "welcome": welcome, "error": err.Error()})
		return
	}
	newer := compareVersions(rel.Version, version) > 0 && rel.assetURL != ""
	writeJSON(w, 200, map[string]any{
		"current": version, "latest": rel.Version, "update": newer, "welcome": welcome,
		"name": rel.Name, "notes": rel.Notes, "url": rel.URL,
	})
}

// compareVersions compares "1.2.3" style strings; missing parts count as 0.
func compareVersions(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		na, nb := num(pa, i), num(pb, i)
		if na != nb {
			if na > nb {
				return 1
			}
			return -1
		}
	}
	return 0
}

func num(p []string, i int) int {
	if i >= len(p) {
		return 0
	}
	s := p[i]
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	n, _ := strconv.Atoi(s[:end])
	return n
}

// ---- update install ----

func handleUpdate(w http.ResponseWriter, r *http.Request, exe string, ln net.Listener) {
	touch()
	// The custom header means a web page on another site can't trigger this.
	if r.Method != http.MethodPost || r.Header.Get("X-AWB-Update") != "1" {
		writeJSON(w, 400, map[string]any{"error": "bad request"})
		return
	}
	if !updating.CompareAndSwap(false, true) {
		writeJSON(w, 409, map[string]any{"error": "An update is already running."})
		return
	}
	fail := func(msg string) {
		updating.Store(false)
		writeJSON(w, 500, map[string]any{"error": msg})
	}
	rel, err := latestRelease(true)
	if err != nil {
		fail("Couldn't reach GitHub to download the update. Check the internet connection and try again.")
		return
	}
	if compareVersions(rel.Version, version) <= 0 || rel.assetURL == "" {
		fail("You already have the latest version.")
		return
	}

	newPath := exe + ".new"
	if err := download(rel.assetURL, newPath); err != nil {
		os.Remove(newPath)
		fail("The download didn't finish. Try again in a minute.")
		return
	}
	// Windows lets a running program be renamed, just not overwritten.
	os.Remove(exe + ".old")
	if err := os.Rename(exe, exe+".old"); err != nil {
		os.Remove(newPath)
		fail("Couldn't replace the app in its current folder. Move AWB Label Maker.exe to your Desktop or Documents folder and try again.")
		return
	}
	if err := os.Rename(newPath, exe); err != nil {
		os.Rename(exe+".old", exe)
		os.Remove(newPath)
		fail("Couldn't replace the app in its current folder. Move AWB Label Maker.exe to your Desktop or Documents folder and try again.")
		return
	}

	port := ln.Addr().(*net.TCPAddr).Port
	writeJSON(w, 200, map[string]any{"ok": true, "version": rel.Version})
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		ln.Close()
		if err := startDetached(exe, "--port", strconv.Itoa(port), "--no-open"); err != nil {
			// Put the old version back so the app still opens next time.
			os.Rename(exe, newPath)
			os.Rename(exe+".old", exe)
		}
		os.Exit(0)
	}()
}

func download(url, dest string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("User-Agent", "awb-label-maker/"+version)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("download returned %s", resp.Status)
	}
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, resp.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n < 100_000 {
		return errors.New("download too small")
	}
	// Must look like a program file before we swap it in.
	head := make([]byte, 2)
	g, err := os.Open(dest)
	if err != nil {
		return err
	}
	defer g.Close()
	if _, err := io.ReadFull(g, head); err != nil {
		return err
	}
	if !isExecutableHeader(head) {
		return errors.New("downloaded file is not a program")
	}
	return nil
}
