package main

import (
	"image"
	"image/color"
)

const markerOpacity uint8 = 190

func drawMarker(dst *image.RGBA, a, b image.Point, t int, c color.RGBA) {
	r := image.Rect(min(a.X, b.X), min(a.Y, b.Y), max(a.X, b.X)+1, max(a.Y, b.Y)+1).Inset(-max(1, t)/2 - 1).Intersect(dst.Bounds())
	dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
	length := dx*dx + dy*dy
	radius := float64(max(1, t)) / 2
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			u := 0.0
			if length > 0 {
				u = max(0, min(1, (float64(x-a.X)*dx+float64(y-a.Y)*dy)/length))
			}
			px, py := float64(x-a.X)-u*dx, float64(y-a.Y)-u*dy
			if px*px+py*py <= radius*radius {
				blendMarkerPixel(dst, x, y, c)
			}
		}
	}
}

func blendMarkerPixel(dst *image.RGBA, x, y int, c color.RGBA) {
	if c.A == 0 || !image.Pt(x, y).In(dst.Bounds()) {
		return
	}
	offset := dst.PixOffset(x, y)
	const denominator = 255 * 255
	alpha := uint32(c.A)
	for channel, tint := range [3]uint8{c.R, c.G, c.B} {
		factor := uint32(denominator) - alpha*(255-uint32(tint))
		dst.Pix[offset+channel] = uint8(uint32(dst.Pix[offset+channel]) * factor / denominator)
	}
}
