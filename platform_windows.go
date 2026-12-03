package main

import (
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

const (
	detachedProcess       = 0x00000008
	createNewProcessGroup = 0x00000200
	createNoWindow        = 0x08000000
)

func openBrowser(url string) {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Run()
}

func startDetached(exe string, args ...string) error {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: detachedProcess | createNewProcessGroup | createNoWindow,
	}
	return cmd.Start()
}

// Windows programs start with "MZ".
func isExecutableHeader(b []byte) bool { return len(b) >= 2 && b[0] == 'M' && b[1] == 'Z' }

// Where the app lives once set up, plus its Desktop and Start menu shortcuts.
// Uses the real folder locations, so a Desktop moved into OneDrive still works.
func installPaths() (exe string, links []string, ok bool) {
	local := knownFolder(folderLocalAppData)
	if local == "" {
		return "", nil, false
	}
	exe = filepath.Join(local, "Programs", appName, appExeName)
	if d := knownFolder(folderDesktop); d != "" {
		links = append(links, filepath.Join(d, appName+".lnk"))
	}
	if p := knownFolder(folderPrograms); p != "" {
		links = append(links, filepath.Join(p, appName+".lnk"))
	}
	return exe, links, true
}

type guid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}

var (
	folderLocalAppData = guid{0xF1B32785, 0x6FBA, 0x4FCF, [8]byte{0x9D, 0x55, 0x7B, 0x8E, 0x7F, 0x15, 0x70, 0x91}}
	folderDesktop      = guid{0xB4BFCC3A, 0xDB2C, 0x424C, [8]byte{0xB0, 0x29, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41}}
	folderPrograms     = guid{0xA77F5D77, 0x2E2B, 0x44C3, [8]byte{0xA6, 0xA2, 0xAB, 0xA6, 0x01, 0x05, 0x4A, 0x51}}

	shell32              = syscall.NewLazyDLL("shell32.dll")
	ole32                = syscall.NewLazyDLL("ole32.dll")
	procGetKnownFolder   = shell32.NewProc("SHGetKnownFolderPath")
	procCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")
	procILCreateFromPath = shell32.NewProc("ILCreateFromPathW")
	procILGetSize        = shell32.NewProc("ILGetSize")
	procILFree           = shell32.NewProc("ILFree")
	procRtlMoveMemory    = syscall.NewLazyDLL("kernel32.dll").NewProc("RtlMoveMemory")
)

func knownFolder(id guid) string {
	var p *uint16
	r, _, _ := procGetKnownFolder.Call(uintptr(unsafe.Pointer(&id)), 0, 0, uintptr(unsafe.Pointer(&p)))
	if r != 0 || p == nil {
		return ""
	}
	defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
	n := 0
	for ptr := unsafe.Pointer(p); *(*uint16)(ptr) != 0; n++ {
		ptr = unsafe.Add(ptr, 2)
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}

// itemIDList asks Windows for the shell item list that identifies path, the
// same data Windows puts in its own shortcuts. Returns nil if it can't.
func itemIDList(path string) []byte {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil
	}
	pidl, _, _ := procILCreateFromPath.Call(uintptr(unsafe.Pointer(p)))
	if pidl == 0 {
		return nil
	}
	defer procILFree.Call(pidl)
	n, _, _ := procILGetSize.Call(pidl)
	if n < 2 || n > 0xFFFF {
		return nil
	}
	out := make([]byte, n)
	procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&out[0])), pidl, n)
	return out
}
