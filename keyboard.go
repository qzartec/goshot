package main

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode"

	"github.com/rajveermalviya/go-wayland/wayland/client"
)

var groupNameRE = regexp.MustCompile(`name\[Group([1-4])\]\s*=\s*"([^"]+)"`)

func keymapGroups(data string) [4]map[uint32]keyDef {
	groups := [4]map[uint32]keyDef{layoutUS, layoutUS, layoutUS, layoutUS}
	for _, m := range groupNameRE.FindAllStringSubmatch(data, -1) {
		index := int(m[1][0] - '1')
		if strings.Contains(strings.ToLower(m[2]), "russian") {
			groups[index] = layoutRU
		}
	}
	return groups
}

func (e *wlEditor) readKeymap(ev client.KeyboardKeymapEvent) {
	f := os.NewFile(uintptr(ev.Fd), "wayland-keymap")
	if f == nil {
		return
	}
	defer f.Close()
	if ev.Format != 1 || ev.Size > 4*1024*1024 {
		return
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(ev.Size)))
	if err != nil {
		fmt.Fprintf(os.Stderr, "goshot: read keyboard layout: %v\n", err)
		return
	}
	e.keyGroups = keymapGroups(string(data))
	if e.xkb != nil {
		e.xkb.close()
	}
	e.xkb = newNativeKeyboard(string(data))
	if e.xkb == nil {
		e.keyboardUnavailable()
	}
}

func closeKeymap(ev client.KeyboardKeymapEvent) {
	if f := os.NewFile(uintptr(ev.Fd), "wayland-keymap"); f != nil {
		_ = f.Close()
	}
}

func (e *wlEditor) keyRune(code uint32) (rune, bool) {
	if e.xkb != nil {
		return e.xkb.keyRune(code)
	}
	layout := e.keyGroups[e.keyGroup%4]
	if layout == nil {
		layout = layoutUS
	}
	key, ok := layout[code]
	if !ok {
		return 0, false
	}
	shifted := e.shift
	if e.caps && unicode.IsLetter(key.normal) {
		shifted = !shifted
	}
	if shifted {
		return key.shift, true
	}
	return key.normal, true
}

func (e *wlEditor) keyboardUnavailable() {
	if e.keyboardWarning != "" {
		return
	}
	e.keyboardWarning = "libxkbcommon is unavailable; keyboard input supports US and Russian layouts only"
	fmt.Fprintln(os.Stderr, "goshot: warning: "+e.keyboardWarning)
}
