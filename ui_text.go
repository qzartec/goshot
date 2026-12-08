package main

import (
	"golang.org/x/image/font"
	"image"
	"image/color"
)

func drawTextInBox(dst *image.RGBA, text string, box image.Rectangle, c color.RGBA, size int, family string) {
	clip := box.Intersect(dst.Bounds())
	if clip.Empty() {
		return
	}
	face := faceFor(size, family)
	metrics := face.Metrics()
	height := (metrics.Ascent + metrics.Descent).Ceil()
	if height > box.Dy() {
		size = max(8, size*box.Dy()/height)
		face = faceFor(size, family)
		metrics = face.Metrics()
	}
	measure := func(s string) int { return font.MeasureString(face, s).Ceil() }
	if measure(text) > box.Dx() {
		runes := []rune(text)
		lo, hi := 0, len(runes)
		for lo < hi {
			mid := (lo + hi + 1) / 2
			if measure(string(runes[:mid])+"…") <= box.Dx() {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		text = string(runes[:lo]) + "…"
	}
	y := box.Min.Y + (box.Dy()-(metrics.Ascent+metrics.Descent).Ceil())/2 + metrics.Ascent.Ceil()
	drawText(dst.SubImage(clip).(*image.RGBA), text, image.Pt(box.Min.X, y), c, size, family)
}
