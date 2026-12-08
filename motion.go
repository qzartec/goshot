package main

import (
	"context"
	"fmt"
	"image"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rajveermalviya/go-wayland/wayland/client"
)

func (e *wlEditor) scheduleMotion() {
	if e.display == nil || e.motionPending || e.done || reducedMotion() {
		return
	}
	moving := false
	for i, target := range e.toolbarTargets() {
		if i >= len(e.motionScales) || math.Abs(e.motionScales[i]-target) > .002 {
			moving = true
			break
		}
	}
	if !moving {
		return
	}
	e.requestFrame()
}

func (e *wlEditor) requestFrame() {
	if e.recordingHidden || e.motionPending || e.done || len(e.screens) == 0 || e.screens[0].surface == nil {
		return
	}
	cb, err := e.screens[0].surface.Frame()
	if err != nil {
		return
	}
	e.motionPending = true
	cb.SetDoneHandler(func(client.CallbackDoneEvent) {
		e.motionPending = false
		if e.done {
			return
		}
		e.composePending()
		e.flush()
	})
	_ = e.screens[0].surface.Commit()
}

func codeRepeats(code uint32) bool {
	switch code {
	case 1, 28, 29, 42, 54, 56, 58, 97, 100, 125, 126:
		return false
	}
	return true
}
func (e *wlEditor) repeatAfter(generation uint64, delay time.Duration) {
	e.after(delay, func() {
		if generation != e.repeatGeneration || (!e.textEditing && e.colorPalette == nil) || e.ctrl || e.repeatRate <= 0 {
			return
		}
		e.onKey(e.repeatKey)
		e.repeatAfter(generation, time.Second/time.Duration(min(e.repeatRate, 1000)))
	})
}

func (e *wlEditor) toolbarTargets() []float64 {
	scales := make([]float64, len(e.buttons))
	for i, b := range e.buttons {
		scales[i] = 1
		if e.hover < 0 || e.colorPalette != nil || e.toolMenu || e.mode != modeNone {
			continue
		}
		if b.action == actOCR {
			if enabled, _ := e.ocrButtonState(); !enabled {
				continue
			}
		}
		cx, cy := rectCenter(b.rect)
		d := math.Hypot(float64(e.lastX-cx), float64(e.lastY-cy))
		radius := float64(e.dp(tbD)) * 1.8
		if radius > 0 && d < radius {
			t := d / radius
			scales[i] += .3432 * (1 - t*t) * (1 - t*t)
		}
	}
	return scales
}

func (e *wlEditor) advanceMotion() {
	targets := e.toolbarTargets()
	if len(e.motionScales) != len(targets) {
		e.motionScales = make([]float64, len(targets))
		for i := range e.motionScales {
			e.motionScales[i] = 1
		}
	}
	now := time.Now()
	elapsed := now.Sub(e.motionAt).Seconds()
	if e.motionAt.IsZero() {
		elapsed = 1.0 / 60
	}
	e.motionAt = now
	amount := 1 - math.Exp(-min(elapsed, .05)*24)
	for i, target := range targets {
		e.motionScales[i] += (target - e.motionScales[i]) * amount
		if math.Abs(e.motionScales[i]-target) < .002 {
			e.motionScales[i] = target
		}
	}
}

func moveSelection(r image.Rectangle, delta image.Point, bounds image.Rectangle) image.Rectangle {
	delta.X = clampInt(delta.X, bounds.Min.X-r.Min.X, bounds.Max.X-r.Max.X)
	delta.Y = clampInt(delta.Y, bounds.Min.Y-r.Min.Y, bounds.Max.Y-r.Max.Y)
	return r.Add(delta)
}

func nextCircleNumber(annos []anno) int {
	n := 0
	for _, a := range annos {
		if a.tool == ToolCircleCount {
			n = max(n, a.num)
		}
	}
	return n + 1
}

func (e *wlEditor) selectionSizeLayout() (image.Rectangle, string, string) {
	nativeRect := e.sourceRect(e.sel)
	a, b := fmt.Sprint(nativeRect.Dx()), fmt.Sprint(nativeRect.Dy())
	if e.sizeEdit == 1 {
		a = e.sizeInput + "|"
	}
	if e.sizeEdit == 2 {
		b = e.sizeInput + "|"
	}
	label := a + " × " + b
	w, h := textWidthSize(label, e.dp(12))+e.dp(20), e.dp(26)
	x := clampInt(e.sel.Min.X, 0, max(0, e.w-w))
	y := e.sel.Min.Y - h - e.dp(10)
	if y < 0 {
		return image.Rectangle{}, a, b
	}
	r := image.Rect(x, y, x+w, y+h)
	for _, button := range e.buttons {
		if r.Overlaps(button.rect.Inset(-e.dp(6))) {
			return image.Rectangle{}, a, b
		}
	}
	return r, a, b
}

func (e *wlEditor) selectionSizeHit(p image.Point) int {
	if e.sel.Empty() {
		return 0
	}
	r, a, _ := e.selectionSizeLayout()
	if r.Empty() || !p.In(r) {
		return 0
	}
	if p.X < r.Min.X+e.dp(10)+textWidthSize(a+" × ", e.dp(12)) {
		return 1
	}
	return 2
}

func (e *wlEditor) applySelectionSize() {
	n, err := strconv.Atoi(e.sizeInput)
	if err != nil || n <= 0 {
		return
	}
	bounds := image.Rect(0, 0, e.w, e.h)
	if !e.canvas.Empty() {
		bounds = e.canvas
	}
	value := n
	if e.original != nil && !e.canvas.Empty() {
		if e.sizeEdit == 1 {
			value = int(math.Round(float64(n) * float64(e.canvas.Dx()) / float64(e.original.Bounds().Dx())))
		} else {
			value = int(math.Round(float64(n) * float64(e.canvas.Dy()) / float64(e.original.Bounds().Dy())))
		}
	}
	if e.sizeEdit == 1 {
		e.sel.Max.X = min(bounds.Max.X, e.sel.Min.X+max(1, value))
	} else {
		e.sel.Max.Y = min(bounds.Max.Y, e.sel.Min.Y+max(1, value))
	}
	e.ocrInvalidate()
	e.ocrSchedule()
}

func (e *wlEditor) drawSelectionSize(dst *image.RGBA) {
	r, a, b := e.selectionSizeLayout()
	if r.Empty() {
		return
	}
	fillRoundRect(dst, r, e.dp(8), colBar)
	drawRoundRectOutline(dst, r, e.dp(8), colBarBor)
	if e.sizeEdit != 0 {
		drawText(dst, "Enter applies", image.Pt(r.Min.X, r.Max.Y+e.dp(16)), colWhite, e.dp(12))
	}
	drawText(dst, a+" × "+b, image.Pt(r.Min.X+e.dp(10), r.Min.Y+e.dp(18)), colWhite, e.dp(12))
}

var motionPreferenceOnce sync.Once
var motionReduced bool

func reducedMotion() bool {
	motionPreferenceOnce.Do(func() {
		if value := os.Getenv("GOSHOT_REDUCED_MOTION"); value != "" {
			motionReduced = value == "1"
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		out, err := exec.CommandContext(ctx, "gsettings", "get", "org.gnome.desktop.interface", "enable-animations").Output()
		motionReduced = err == nil && strings.TrimSpace(string(out)) == "false"
	})
	return motionReduced
}
