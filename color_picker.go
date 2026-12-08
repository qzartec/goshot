package main

import (
	"fmt"
	"image"
	"image/color"
)

func (e *wlEditor) sampledColor(p image.Point) (color.RGBA, bool) {
	if e.bright == nil || !p.In(e.bright.Bounds()) {
		return color.RGBA{}, false
	}
	var sample color.Color = e.bright.At(p.X, p.Y)
	if e.original != nil && !e.canvas.Empty() {
		if !p.In(e.canvas) {
			return color.RGBA{}, false
		}
		b := e.original.Bounds()
		x := b.Min.X + (p.X-e.canvas.Min.X)*b.Dx()/e.canvas.Dx()
		y := b.Min.Y + (p.Y-e.canvas.Min.Y)*b.Dy()/e.canvas.Dy()
		sample = e.original.At(x, y)
	}
	c := color.NRGBAModel.Convert(sample).(color.NRGBA)
	return color.RGBA{c.R, c.G, c.B, 255}, true
}

func (e *wlEditor) acceptPickedColor(p image.Point) {
	c, ok := e.sampledColor(p)
	if !ok {
		return
	}
	e.col, e.customCol, e.hasCustom = c, c, true
	e.pickingColor = false
	if e.textEditing && e.textAnno != nil {
		e.textAnno.col = c
	}
	e.persistSettings(true)
	e.compose(true)
	e.flush()
}

func (e *wlEditor) cancelColorPicker() {
	e.pickingColor = false
	e.compose(true)
	e.flush()
}

func (e *wlEditor) drawColorPicker(dst *image.RGBA) {
	if !e.pickingColor {
		return
	}
	p := image.Pt(e.lastX, e.lastY)
	c, ok := e.sampledColor(p)
	if !ok {
		return
	}
	const cells = 9
	cell := e.dp(9)
	pad := e.dp(10)
	side := cells * cell
	w, h := max(side+2*pad, e.dp(180)), side+e.dp(66)
	x, y := p.X+e.dp(24), p.Y+e.dp(24)
	if x+w > e.w {
		x = p.X - w - e.dp(24)
	}
	if y+h > e.h {
		y = p.Y - h - e.dp(24)
	}
	x = clampInt(x, 0, max(0, e.w-w))
	y = clampInt(y, 0, max(0, e.h-h))
	panel := image.Rect(x, y, x+w, y+h)
	fillRoundRect(dst, panel, e.dp(12), colBar)
	drawRoundRectOutline(dst, panel, e.dp(12), colBarBor)
	origin := image.Pt(x+(w-side)/2, y+pad)
	for row := 0; row < cells; row++ {
		for col := 0; col < cells; col++ {
			sample := p.Add(image.Pt(col-cells/2, row-cells/2))
			pixel, valid := e.sampledColor(sample)
			if !valid {
				pixel = colBubble
			}
			r := image.Rect(origin.X+col*cell, origin.Y+row*cell, origin.X+(col+1)*cell, origin.Y+(row+1)*cell)
			fillRect(dst, r, pixel)
		}
	}
	center := origin.Add(image.Pt((cells/2)*cell, (cells/2)*cell))
	drawRectOutline(dst, image.Rectangle{Min: center, Max: center.Add(image.Pt(cell, cell))}, e.dp(1), colWhite)
	label := fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
	drawText(dst, label, image.Pt(x+pad, y+side+e.dp(30)), colWhite, e.dp(16))
	drawText(dst, "Click to pick · Esc to cancel", image.Pt(x+pad, y+h-e.dp(10)), colWhite, e.dp(11))
	drawCircleRing(dst, p.X, p.Y, e.dp(7), e.dp(2), colWhite)
}
