package main

import (
	"image"
	"image/draw"
	"math"
)

func pinPresentation(src *image.RGBA, desktop image.Point, scale float64) (imagePresentation, *image.RGBA) {
	plan := planImagePresentation(src.Bounds().Size(), desktop, scale, false)
	frame := image.NewRGBA(image.Rectangle{Max: plan.buffer})
	preview := fitRGBA(src, plan.canvas.Dx(), plan.canvas.Dy())
	draw.Draw(frame, plan.canvas, preview, image.Point{}, draw.Src)
	return plan, frame
}

func (p *pinView) dp(n int) int { return max(1, int(math.Round(float64(n)*max(1, p.uiScale)))) }
func (p *pinView) point(x, y float64) image.Point {
	if p.logical.X == 0 || p.logical.Y == 0 {
		return image.Pt(int(x), int(y))
	}
	return image.Pt(int(x*float64(p.w)/float64(p.logical.X)), int(y*float64(p.h)/float64(p.logical.Y)))
}

func pinWindowPresentation(src *image.RGBA, desktop image.Point, scale float64) (imagePresentation, *image.RGBA) {
	scale = max(1, scale)
	size := src.Bounds().Size().Add(image.Pt(int(float64(pinHistoryWidth+4)*scale), int(4*scale)))
	size.Y = max(size.Y, int(480*scale))
	plan := planImagePresentation(size, desktop, scale, false)
	return plan, image.NewRGBA(image.Rectangle{Max: plan.buffer})
}
