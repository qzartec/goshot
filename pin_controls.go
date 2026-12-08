package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
)

func (p *pinView) pinCloseRect() image.Rectangle {
	d, gap := p.dp(24), p.dp(9)
	return image.Rect(p.w-gap-d, gap, p.w-gap, gap+d)
}

func (p *pinView) pinCloseHit(point image.Point) bool {
	r := p.pinCloseRect()
	cx, cy := rectCenter(r)
	return math.Hypot(float64(point.X-cx), float64(point.Y-cy)) <= float64(r.Dx())/2
}

func (p *pinView) pinHandles() []image.Rectangle {
	area, _ := p.pinRects()
	cx, cy := rectCenter(area)
	half, long := p.dp(4), p.dp(14)
	return []image.Rectangle{
		image.Rect(cx-long, area.Min.Y, cx+long, area.Min.Y+2*half),
		image.Rect(cx-long, area.Max.Y-2*half, cx+long, area.Max.Y),
		image.Rect(area.Min.X, cy-long, area.Min.X+2*half, cy+long),
		image.Rect(area.Max.X-2*half, cy-long, area.Max.X, cy+long),
	}
}

func (p *pinView) pinResizeEdge(point image.Point) uint32 {
	for i, r := range p.pinHandles() {
		if point.In(r.Inset(-p.dp(3))) {
			return []uint32{1, 2, 4, 8}[i]
		}
	}
	return 0
}

func (p *pinView) drawPinControls() {
	for _, r := range p.pinHandles() {
		fillRoundRect(p.frame, r, p.dp(3), pinOrange)
	}
	r := p.pinCloseRect()
	cx, cy := rectCenter(r)
	drawCircleAA(p.frame, cx, cy, r.Dx()/2, color.RGBA{38, 40, 44, 255}, pinOrange, p.dp(1))
	d := p.dp(4)
	drawLine(p.frame, image.Pt(cx-d, cy-d), image.Pt(cx+d, cy+d), p.dp(2), colWhite)
	drawLine(p.frame, image.Pt(cx+d, cy-d), image.Pt(cx-d, cy+d), p.dp(2), colWhite)
}

func (p *pinView) applyPinSize(logical image.Point) error {
	if logical == p.logical {
		return nil
	}
	size := image.Pt(max(1, int(math.Round(float64(logical.X)*p.uiScale))), max(1, int(math.Round(float64(logical.Y)*p.uiScale))))
	view := image.NewRGBA(image.Rectangle{Max: size})
	nb, err := p.newBuffer(view)
	if err != nil {
		return err
	}
	old := p.buf
	p.logical = logical
	p.w, p.h = size.X, size.Y
	p.img = view
	p.frame = view
	p.buf = nb
	if old != nil && old.released {
		old.free()
		delete(p.liveBufs, old)
	}
	return nil
}

func (p *pinView) finishPinConfigure() {
	if p.pendingSize.X > 0 && p.pendingSize.Y > 0 {
		size := p.pendingSize
		p.pendingSize = image.Point{}
		if err := p.applyPinSize(size); err != nil {
			fmt.Fprintf(os.Stderr, "goshot: resize pin: %v\n", err)
		}
	}
	if p.viewport != nil {
		_ = p.viewport.SetDestination(int32(p.logical.X), int32(p.logical.Y))
	}
}
