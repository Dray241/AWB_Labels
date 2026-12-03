package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"unicode/utf16"
)

// makeShortcut builds a Windows .lnk file (MS-SHLLINK format) that points at
// target. Written by hand so the app needs no extra libraries. idList is the
// target's shell item list from Windows itself (see itemIDList); Explorer
// won't show a shortcut without one.
func makeShortcut(target, description string, idList []byte) []byte {
	const (
		hasTargetIDList = 0x00000001
		hasLinkInfo     = 0x00000002
		hasName         = 0x00000004
		hasWorkingDir   = 0x00000010
		hasIconLocation = 0x00000040
		isUnicode       = 0x00000080
	)
	le := binary.LittleEndian
	var b bytes.Buffer
	w := func(v any) { binary.Write(&b, le, v) }

	// ShellLinkHeader (76 bytes)
	w(uint32(0x4C))
	b.Write([]byte{0x01, 0x14, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00, 0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46})
	flags := uint32(hasLinkInfo | hasName | hasWorkingDir | hasIconLocation | isUnicode)
	if len(idList) > 0 {
		flags |= hasTargetIDList
	}
	w(flags)
	w(uint32(0x20))           // FILE_ATTRIBUTE_ARCHIVE
	b.Write(make([]byte, 24)) // creation, access, write times
	w(uint32(0))              // file size
	w(int32(0))               // icon index
	w(uint32(1))              // SW_SHOWNORMAL
	w(uint16(0))              // hotkey
	b.Write(make([]byte, 10)) // reserved

	if len(idList) > 0 {
		w(uint16(len(idList)))
		b.Write(idList)
	}

	// LinkInfo with both ANSI and Unicode local paths
	ansi := append(toANSI(target), 0)
	uni := append(utf16Bytes(target), 0, 0)
	volume := []byte{}
	{
		var v bytes.Buffer
		binary.Write(&v, le, uint32(0x11)) // VolumeIDSize
		binary.Write(&v, le, uint32(3))    // DRIVE_FIXED
		binary.Write(&v, le, uint32(0))    // serial
		binary.Write(&v, le, uint32(0x10)) // label offset
		v.WriteByte(0)                     // empty label
		volume = v.Bytes()
	}
	const headerSize = 0x24
	volOff := uint32(headerSize)
	baseOff := volOff + uint32(len(volume))
	suffixOff := baseOff + uint32(len(ansi))
	uniBaseOff := suffixOff + 1
	pad := uniBaseOff % 2 // keep the Unicode path on an even offset
	uniBaseOff += pad
	uniSuffixOff := uniBaseOff + uint32(len(uni))
	total := uniSuffixOff + 2
	w(total)
	w(uint32(headerSize))
	w(uint32(1)) // VolumeIDAndLocalBasePath
	w(volOff)
	w(baseOff)
	w(uint32(0)) // no network path
	w(suffixOff)
	w(uniBaseOff)
	w(uniSuffixOff)
	b.Write(volume)
	b.Write(ansi)
	b.WriteByte(0) // common path suffix (ANSI, empty)
	if pad == 1 {
		b.WriteByte(0)
	}
	b.Write(uni)
	b.Write([]byte{0, 0}) // common path suffix (Unicode, empty)

	// StringData, in the order the format requires
	str := func(s string) {
		u := utf16.Encode([]rune(s))
		w(uint16(len(u)))
		for _, c := range u {
			w(c)
		}
	}
	str(description)
	str(filepath.Dir(target))
	str(target) // icon comes from the .exe itself

	w(uint32(0)) // terminal block
	return b.Bytes()
}

func utf16Bytes(s string) []byte {
	var b bytes.Buffer
	for _, c := range utf16.Encode([]rune(s)) {
		binary.Write(&b, binary.LittleEndian, c)
	}
	return b.Bytes()
}

// Plain ASCII copy for the legacy path field; Windows prefers the Unicode one.
func toANSI(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r < 128 {
			out = append(out, byte(r))
		} else {
			out = append(out, '?')
		}
	}
	return out
}

func writeShortcut(path, target, description string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, makeShortcut(target, description, itemIDList(target)), 0o644)
}

// needsShortcut reports whether path is missing, or is one of our own
// shortcuts made by v1.3.0, which lacked the item list Explorer needs.
func needsShortcut(path string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return errors.Is(err, os.ErrNotExist)
	}
	if len(b) < 76 || b[20]&0x01 != 0 {
		return false
	}
	return bytes.Contains(b, utf16Bytes(shortcutDesc))
}
