package main

import (
	"bytes"
	"image"
	"strings"
)

func changedTiles(previous []byte, frame *image.RGBA) []image.Rectangle {
	bounds := frame.Bounds()
	if len(previous) != len(frame.Pix) {
		return []image.Rectangle{bounds}
	}
	var dirty []image.Rectangle
	const tile = 64
	for y := bounds.Min.Y; y < bounds.Max.Y; y += tile {
		for x := bounds.Min.X; x < bounds.Max.X; x += tile {
			r := image.Rect(x, y, min(x+tile, bounds.Max.X), min(y+tile, bounds.Max.Y))
			for row := r.Min.Y; row < r.Max.Y; row++ {
				offset := frame.PixOffset(r.Min.X, row)
				end := offset + r.Dx()*4
				if !bytes.Equal(previous[offset:end], frame.Pix[offset:end]) {
					dirty = append(dirty, r)
					break
				}
			}
		}
	}
	return dirty
}
func (e *wlEditor) prepareDamage() {
	if !e.frameChanged {
		return
	}
	tiles := changedTiles(e.previousFrame, e.frame)
	if len(e.previousFrame) != len(e.frame.Pix) {
		e.previousFrame = make([]byte, len(e.frame.Pix))
		e.xrgbFrame = make([]byte, len(e.frame.Pix))
	}
	for _, r := range tiles {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			offset := e.frame.PixOffset(r.Min.X, y)
			end := offset + r.Dx()*4
			copy(e.previousFrame[offset:end], e.frame.Pix[offset:end])
			for i := offset; i < end; i += 4 {
				e.xrgbFrame[i], e.xrgbFrame[i+1], e.xrgbFrame[i+2], e.xrgbFrame[i+3] = e.frame.Pix[i+2], e.frame.Pix[i+1], e.frame.Pix[i], 0
			}
		}
		for _, s := range e.screens {
			s.damage = s.damage.Union(r.Intersect(s.rect))
		}
	}
	e.frameChanged = false
}
func copyNativeDamage(dst, src []byte, frame *image.RGBA, screen, damage image.Rectangle) {
	for y := damage.Min.Y; y < damage.Max.Y; y++ {
		source := frame.PixOffset(damage.Min.X, y)
		target := ((y-screen.Min.Y)*screen.Dx() + damage.Min.X - screen.Min.X) * 4
		copy(dst[target:target+damage.Dx()*4], src[source:source+damage.Dx()*4])
	}
}

func (e *wlEditor) uiBounds() image.Rectangle {
	if e.settingsOpen {
		return image.Rect(0, 0, e.w, e.h)
	}
	bounds := e.ocrNoticeRect()
	if e.captureWarning != "" {
		bounds = bounds.Union(image.Rect(0, 0, e.w, e.dp(95+24*strings.Count(e.captureWarning, "\n"))))
	}
	if e.keyboardWarning != "" {
		bounds = bounds.Union(image.Rect(0, e.h-e.dp(50), e.w, e.h))
	}
	if e.idleWarning != "" {
		bounds = bounds.Union(image.Rect(0, 0, e.w, e.dp(60)))
	}
	for _, b := range e.buttons {
		bounds = bounds.Union(b.rect.Inset(-e.dp(32)))
	}
	if e.hover >= 0 && e.hover < len(e.buttons) {
		label := e.buttonTooltip(e.buttons[e.hover])
		if r, ok := e.tooltipRect(e.hover, textWidthSize(label, e.dp(13))+e.dp(16), e.dp(24)); ok {
			bounds = bounds.Union(r.Inset(-e.dp(12)))
		}
	}
	return bounds.Intersect(image.Rect(0, 0, e.w, e.h))
}
func (e *wlEditor) composeUI() {
	if e.display == nil || !e.presented {
		e.compose(true)
		return
	}
	e.needsRedraw = true
	e.requestFrame()
}
func (e *wlEditor) composePending() {
	full := e.fullRedraw
	region := e.pendingRegion
	e.pendingRegion = image.Rectangle{}
	e.needsRedraw, e.fullRedraw = false, false
	clip := e.uiBounds().Union(e.lastUIBounds).Union(region).Intersect(e.frame.Bounds())
	if full || clip.Empty() || e.colorPalette != nil || e.toolMenu || e.pickingColor || ((e.mode != modeNone || e.current != nil) && region.Empty()) {
		e.composeNow(true)
		return
	}
	frame := e.frame
	e.frame = frame.SubImage(clip).(*image.RGBA)
	e.composeNow(true)
	e.frame = frame
}

func (e *wlEditor) composeSelection() {
	if e.display == nil || !e.presented {
		e.compose(true)
		return
	}
	e.layoutToolbar()
	e.pendingRegion = e.pendingRegion.Union(e.lastSelection.Inset(-e.dp(60))).Union(e.sel.Inset(-e.dp(60)))
	e.needsRedraw = true
	e.requestFrame()
}
