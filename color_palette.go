package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
)

type colorPaletteState struct {
	target  int
	format  int
	input   string
	caret   int
	all     bool
	focused bool
	manual  bool
}

type colorPaletteLayout struct {
	panel, title, hint, input, example, status, cancel, selectButton image.Rectangle
	tabs                                                             [3]image.Rectangle
	cells                                                            []image.Rectangle
	colors                                                           []color.RGBA
	scale                                                            float64
}

func colorHex(c color.RGBA) string { return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B) }

func (e *wlEditor) paletteColors() []color.RGBA {
	colors := append([]color.RGBA(nil), palette...)
	for i, c := range e.swatches {
		if c.A != 0 {
			colors[i] = c
		}
	}
	return colors
}

func (e *wlEditor) paletteTargetColor(index int) (color.RGBA, bool) {
	if index >= 0 && index < len(palette) {
		return e.paletteColors()[index], true
	}
	if index == len(palette) && e.hasCustom {
		return e.customCol, true
	}
	return color.RGBA{}, false
}

func (e *wlEditor) openColorPalette(index int) {
	initial, ok := e.paletteTargetColor(index)
	if !ok {
		return
	}
	e.colorPalette = &colorPaletteState{target: index, input: colorHex(initial), caret: 7, all: true, focused: true}
	e.hover = -1
	e.toolMenuDrag = 0
	e.fontOpen = false
	e.repeatGeneration++
	e.compose(true)
	e.flush()
}

func (e *wlEditor) closeColorPalette() {
	e.colorPalette = nil
	e.repeatGeneration++
	e.compose(true)
	e.flush()
}

func (e *wlEditor) applyPaletteColor(c color.RGBA) {
	if e.colorPalette == nil {
		return
	}
	index := e.colorPalette.target
	if index >= 0 && index < len(palette) {
		e.swatches[index] = c
	} else if index == len(palette) && e.hasCustom {
		e.customCol = c
	} else {
		return
	}
	e.col = c
	if e.textEditing && e.textAnno != nil {
		e.textAnno.col = c
	}
	e.persistSettings(true)
	e.closeColorPalette()
}

func paletteGridColor(row, col int) color.RGBA {
	if row == 6 {
		v := uint8(math.Round(float64(col) * 255 / 11))
		return color.RGBA{v, v, v, 255}
	}
	s, v := 1.0, 1.0
	if row < 3 {
		s = float64(row+1) / 4
	}
	if row > 3 {
		v = 1 - float64(row-3)*0.25
	}
	h := float64(col) / 2
	x := v * s * (1 - math.Abs(math.Mod(h, 2)-1))
	c, m := v*s, v*(1-s)
	var r, g, b float64
	switch int(h) {
	case 0:
		r, g = c, x
	case 1:
		r, g = x, c
	case 2:
		g, b = c, x
	case 3:
		g, b = x, c
	case 4:
		r, b = x, c
	case 5:
		r, b = c, x
	}
	return color.RGBA{uint8(math.Round((r + m) * 255)), uint8(math.Round((g + m) * 255)), uint8(math.Round((b + m) * 255)), 255}
}

func (e *wlEditor) colorPaletteLayout() colorPaletteLayout {
	scale := math.Min(e.drawScale(), math.Min(float64(e.w)/472, float64(e.h)/490))
	dp := func(v int) int { return max(1, int(math.Round(float64(v)*scale))) }
	w, h := dp(448), dp(466)
	x, y := (e.w-w)/2, (e.h-h)/2
	r := func(a, b, c, d int) image.Rectangle { return image.Rect(x+dp(a), y+dp(b), x+dp(c), y+dp(d)) }
	L := colorPaletteLayout{
		panel: image.Rect(x, y, x+w, y+h), title: r(20, 14, 428, 42), hint: r(20, 44, 428, 66),
		example: r(20, 330, 428, 352), input: r(20, 356, 428, 394), status: r(20, 398, 428, 420),
		cancel: r(220, 428, 316, 452), selectButton: r(328, 428, 428, 452), scale: scale,
	}
	for i := range L.tabs {
		L.tabs[i] = r(20+i*136, 294, 148+i*136, 322)
	}
	for row := 0; row < 7; row++ {
		for col := 0; col < 12; col++ {
			L.cells = append(L.cells, r(20+col*34, 78+row*28, 52+col*34, 104+row*28))
			L.colors = append(L.colors, paletteGridColor(row, col))
		}
	}
	return L
}

func colorInput(format int, c color.RGBA) string {
	switch format {
	case 1:
		return fmt.Sprintf("%d, %d, %d", c.R, c.G, c.B)
	case 2:
		cyan, magenta, yellow, black := color.RGBToCMYK(c.R, c.G, c.B)
		return fmt.Sprintf("%.1f, %.1f, %.1f, %.1f", float64(cyan)*100/255, float64(magenta)*100/255, float64(yellow)*100/255, float64(black)*100/255)
	default:
		return colorHex(c)
	}
}

func parsePaletteInput(format int, value string) (color.RGBA, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	if format == 0 {
		value = strings.TrimPrefix(value, "#")
		if len(value) != 3 && len(value) != 6 {
			return color.RGBA{}, false
		}
		return parseColor("#" + value)
	}
	prefix, count, limit := "rgb", 3, 255.0
	if format == 2 {
		prefix, count, limit = "cmyk", 4, 100
	}
	if strings.HasPrefix(value, prefix+"(") && strings.HasSuffix(value, ")") {
		value = value[len(prefix)+1 : len(value)-1]
	}
	parts := strings.Split(value, ",")
	if len(parts) != count {
		return color.RGBA{}, false
	}
	var vals [4]float64
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if format == 2 {
			part = strings.TrimSpace(strings.TrimSuffix(part, "%"))
		}
		v, err := strconv.ParseFloat(part, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > limit || (format == 1 && v != math.Trunc(v)) {
			return color.RGBA{}, false
		}
		vals[i] = v
	}
	if format == 1 {
		return color.RGBA{uint8(vals[0]), uint8(vals[1]), uint8(vals[2]), 255}, true
	}
	component := func(v float64) uint8 { return uint8(math.Round(255 * (1 - v/100) * (1 - vals[3]/100))) }
	return color.RGBA{component(vals[0]), component(vals[1]), component(vals[2]), 255}, true
}

func (e *wlEditor) palettePress(p image.Point, button int) {
	L, state := e.colorPaletteLayout(), e.colorPalette
	e.lastX, e.lastY = p.X, p.Y
	if button == 3 {
		e.closeColorPalette()
		return
	}
	if button != 1 {
		return
	}
	if !p.In(L.panel) || p.In(L.cancel) {
		e.closeColorPalette()
		return
	}
	for i, cell := range L.cells {
		if p.In(cell) {
			e.applyPaletteColor(L.colors[i])
			return
		}
	}
	for i, tab := range L.tabs {
		if p.In(tab) {
			c, ok := parsePaletteInput(state.format, state.input)
			if !ok {
				c, _ = e.paletteTargetColor(state.target)
			}
			state.format, state.input = i, colorInput(i, c)
			state.caret, state.all, state.focused = len(state.input), true, true
			e.compose(true)
			e.flush()
			return
		}
	}
	if p.In(L.input) {
		state.focused, state.all = true, true
		state.caret = len(state.input)
	}
	if p.In(L.selectButton) && state.manual {
		if c, ok := parsePaletteInput(state.format, state.input); ok {
			e.applyPaletteColor(c)
			return
		}
	}
	e.compose(true)
	e.flush()
}

func (e *wlEditor) paletteKey(code uint32) {
	state := e.colorPalette
	if code == 1 {
		e.closeColorPalette()
		return
	}
	if code == 28 {
		if state.manual {
			if c, ok := parsePaletteInput(state.format, state.input); ok {
				e.applyPaletteColor(c)
			}
		}
		return
	}
	if !state.focused {
		return
	}
	if e.ctrl {
		if code == 30 {
			state.all = true
			e.compose(true)
			e.flush()
		}
		return
	}
	switch code {
	case 105:
		if state.all {
			state.caret = 0
		} else {
			state.caret = max(0, state.caret-1)
		}
		state.all = false
	case 106:
		if state.all {
			state.caret = len(state.input)
		} else {
			state.caret = min(len(state.input), state.caret+1)
		}
		state.all = false
	case 102:
		state.caret, state.all = 0, false
	case 107:
		state.caret, state.all = len(state.input), false
	case 14, 111:
		if state.all {
			state.input, state.caret = "", 0
		} else if code == 14 && state.caret > 0 {
			state.input = state.input[:state.caret-1] + state.input[state.caret:]
			state.caret--
		} else if code == 111 && state.caret < len(state.input) {
			state.input = state.input[:state.caret] + state.input[state.caret+1:]
		}
		state.all, state.manual = false, true
	default:
		if r, ok := e.keyRune(code); ok && r >= 32 && r < 127 {
			if state.all {
				state.input, state.caret = "", 0
			}
			if len(state.input) < 80 {
				state.input = state.input[:state.caret] + string(r) + state.input[state.caret:]
				state.caret++
				state.manual, state.all = true, false
			}
		}
	}
	e.compose(true)
	e.flush()
}

func (e *wlEditor) drawColorPalette(dst *image.RGBA) {
	state := e.colorPalette
	if state == nil {
		return
	}
	L := e.colorPaletteLayout()
	dp := func(v int) int { return max(1, int(math.Round(float64(v)*L.scale))) }
	fillRoundRect(dst, L.panel, dp(14), color.RGBA{29, 30, 33, 255})
	drawRoundRectOutline(dst, L.panel, dp(14), colBarBor)
	title := fmt.Sprintf("Edit color %d", state.target+1)
	drawTextInBox(dst, title, L.title, colWhite, dp(20), "")
	drawTextInBox(dst, "Click a color to apply it immediately", L.hint, color.RGBA{180, 183, 190, 255}, dp(14), "")
	p := image.Pt(e.lastX, e.lastY)
	for i, cell := range L.cells {
		fillRoundRect(dst, cell, dp(3), L.colors[i])
		if p.In(cell) {
			drawRoundRectOutline(dst, cell, dp(3), colWhite)
		}
	}
	for i, label := range []string{"HEX", "RGB", "CMYK"} {
		fill := colBubble
		if i == state.format {
			fill = colHover
		}
		fillRoundRect(dst, L.tabs[i], dp(6), fill)
		if i == state.format {
			drawRoundRectOutline(dst, L.tabs[i], dp(6), colAccent)
		}
		drawTextInBox(dst, label, image.Rect(L.tabs[i].Min.X+dp(10), L.tabs[i].Min.Y, L.tabs[i].Max.X-dp(10), L.tabs[i].Max.Y), colWhite, dp(14), "")
	}
	examples := []string{"HEX: #FF8000", "RGB: 255, 128, 0", "CMYK: 0, 50, 100, 0 (%)"}
	drawTextInBox(dst, examples[state.format], L.example, color.RGBA{180, 183, 190, 255}, dp(13), "")
	fillRoundRect(dst, L.input, dp(6), colDim)
	drawRoundRectOutline(dst, L.input, dp(6), colAccent)
	textBox := L.input.Inset(dp(10))
	textBox.Max.X -= dp(34)
	if state.all && state.focused {
		fillRect(dst, textBox, colHover)
	}
	visible, caret := state.input, state.caret
	for caret > 0 && textWidthSize(visible[:caret], dp(15)) > textBox.Dx()-dp(3) {
		visible = visible[1:]
		caret--
	}
	drawTextInBox(dst, visible, textBox, colWhite, dp(15), "")
	if state.focused && !state.all {
		x := textBox.Min.X + textWidthSize(visible[:caret], dp(15))
		drawLine(dst, image.Pt(x, textBox.Min.Y), image.Pt(x, textBox.Max.Y), dp(1), colWhite)
	}
	c, valid := parsePaletteInput(state.format, state.input)
	if valid {
		fillRoundRect(dst, image.Rect(L.input.Max.X-dp(34), L.input.Min.Y+dp(8), L.input.Max.X-dp(10), L.input.Max.Y-dp(8)), dp(3), c)
	}
	status, tint := "Enter a value, then press Select", color.RGBA{180, 183, 190, 255}
	if state.manual && !valid {
		status, tint = "Invalid value or component out of range", colAccent
	}
	drawTextInBox(dst, status, L.status, tint, dp(13), "")
	for _, b := range []struct {
		rect  image.Rectangle
		label string
	}{{L.cancel, "Cancel"}, {L.selectButton, "Select"}} {
		fill, text := colBubble, colWhite
		if b.label == "Select" {
			if valid && state.manual {
				fill = colAccent
			} else {
				text = color.RGBA{115, 118, 125, 255}
			}
		}
		fillRoundRect(dst, b.rect, dp(6), fill)
		drawTextInBox(dst, b.label, b.rect.Inset(dp(5)), text, dp(14), "")
	}
}
