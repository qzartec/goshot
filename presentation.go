package main

import (
	"image"
	"math"
)

type imagePresentation struct {
	buffer, logical image.Point
	canvas          image.Rectangle
	scale           float64
}

func planImagePresentation(source, desktop image.Point, deviceScale float64, controls bool, logicalSource ...image.Point) imagePresentation {
	source.X, source.Y = max(1, source.X), max(1, source.Y)
	deviceScale = max(1, deviceScale)
	maxW, maxH := min(desktop.X, max(120, desktop.X-64)), min(desktop.Y, max(120, desktop.Y-96))
	maxW, maxH = min(1400, maxW), min(1000, maxH)
	minW, minH := 240, 260
	if controls {
		minW, minH = 720, 480
	}
	pad := 24
	header := 0
	if controls {
		header = tbMargin + tbD + tbOffset - pad
	}
	if !controls {
		pad = 0
	}
	bottomPad := pad
	if controls {
		bottomPad = tbGap
	}
	natural := image.Pt(max(1, int(math.Round(float64(source.X)/deviceScale))), max(1, int(math.Round(float64(source.Y)/deviceScale))))
	if len(logicalSource) > 0 && logicalSource[0].X > 0 && logicalSource[0].Y > 0 {
		natural = logicalSource[0]
	}
	logicalW := clampInt(natural.X+2*pad, min(minW, maxW), maxW)
	footer := 0
	if controls {
		columns := max(1, (logicalW-2*tbMargin+tbGap)/(tbD+tbGap))
		footer = min(3, (len((&wlEditor{}).toolbarItems())+columns-1)/columns)*(tbD+tbGap) + 2*tbMargin
		footer = min(footer, maxH/3)
	}
	logicalH := clampInt(natural.Y+pad+bottomPad+header+footer, min(minH, maxH), maxH)
	ratio := min(4, math.Ceil(deviceScale))
	buffer := image.Pt(logicalW*int(ratio), logicalH*int(ratio))
	top := int(float64(pad+header) * ratio)
	bottom := buffer.Y - int(float64(footer+bottomPad)*ratio)
	available := image.Pt(max(1, buffer.X-int(float64(2*pad)*ratio)), max(1, bottom-top))
	zoom := min(float64(natural.X)*ratio/float64(source.X), float64(natural.Y)*ratio/float64(source.Y), float64(available.X)/float64(source.X), float64(available.Y)/float64(source.Y))
	preview := image.Pt(max(1, int(math.Round(float64(source.X)*zoom))), max(1, int(math.Round(float64(source.Y)*zoom))))
	x := (buffer.X - preview.X) / 2
	y := top + max(0, (bottom-top-preview.Y)/2)
	return imagePresentation{buffer: buffer, logical: image.Pt(logicalW, logicalH), canvas: image.Rect(x, y, x+preview.X, y+preview.Y), scale: ratio}
}

func fitLogicalSize(buffer, limit image.Point) image.Point {
	if limit.X <= 0 || limit.Y <= 0 || buffer.X <= 0 || buffer.Y <= 0 {
		return image.Point{}
	}
	ratio := min(float64(limit.X)/float64(buffer.X), float64(limit.Y)/float64(buffer.Y))
	return image.Pt(max(1, int(math.Floor(float64(buffer.X)*ratio))), max(1, int(math.Floor(float64(buffer.Y)*ratio))))
}

func (e *wlEditor) drawScale() float64 {
	if e.uiScale > 0 {
		return e.uiScale
	}
	return float64(max(1, e.scale))
}

func (s *editScreen) bufferPoint(x, y float64) image.Point {
	if s.logical.X > 0 && s.logical.Y > 0 {
		return s.rect.Min.Add(image.Pt(int(x*float64(s.rect.Dx())/float64(s.logical.X)), int(y*float64(s.rect.Dy())/float64(s.logical.Y))))
	}
	return s.rect.Min.Add(image.Pt(int(x*float64(s.scale)), int(y*float64(s.scale))))
}

func (e *wlEditor) recordingFractions() [4]float64 {
	bounds := image.Rect(0, 0, e.w, e.h)
	if !e.canvas.Empty() {
		bounds = e.canvas
	}
	if bounds.Empty() {
		return [4]float64{0, 0, 1, 1}
	}
	r := e.sel.Intersect(bounds)
	return [4]float64{float64(r.Min.X-bounds.Min.X) / float64(bounds.Dx()), float64(r.Min.Y-bounds.Min.Y) / float64(bounds.Dy()), float64(r.Max.X-bounds.Min.X) / float64(bounds.Dx()), float64(r.Max.Y-bounds.Min.Y) / float64(bounds.Dy())}
}

func (e *wlEditor) sourceRect(r image.Rectangle) image.Rectangle {
	if e.original == nil || e.canvas.Empty() {
		return r.Intersect(image.Rect(0, 0, e.w, e.h))
	}
	r = r.Intersect(e.canvas)
	b := e.original.Bounds()
	sx, sy := float64(b.Dx())/float64(e.canvas.Dx()), float64(b.Dy())/float64(e.canvas.Dy())
	return image.Rect(b.Min.X+int(math.Round(float64(r.Min.X-e.canvas.Min.X)*sx)), b.Min.Y+int(math.Round(float64(r.Min.Y-e.canvas.Min.Y)*sy)), b.Min.X+int(math.Round(float64(r.Max.X-e.canvas.Min.X)*sx)), b.Min.Y+int(math.Round(float64(r.Max.Y-e.canvas.Min.Y)*sy))).Intersect(b)
}

func (e *wlEditor) renderOriginalPNG() ([]byte, error) {
	if e.original == nil || e.canvas.Empty() {
		return nil, image.ErrFormat
	}
	b := e.original.Bounds()
	if b.Empty() {
		return nil, image.ErrFormat
	}
	source := toRGBA(e.original)
	factor := float64(b.Dx()) / float64(e.canvas.Dx())
	native := &wlEditor{w: b.Dx(), h: b.Dy(), scale: e.scale, uiScale: e.drawScale() * factor, bright: source, dim: source, font: e.font, thick: e.thick, textSize: e.textSize, numberSize: e.numberSize}
	native.sel = e.sourceRect(e.sel).Sub(b.Min)
	point := func(p image.Point) image.Point {
		return image.Pt(int(math.Round(float64(p.X-e.canvas.Min.X)*factor)), int(math.Round(float64(p.Y-e.canvas.Min.Y)*float64(b.Dy())/float64(e.canvas.Dy()))))
	}
	for _, a := range e.annos {
		a.start, a.end = point(a.start), point(a.end)
		a.strokeScale = e.annoScale(&a) * factor
		points := make([]image.Point, len(a.points))
		for i, p := range a.points {
			points[i] = point(p)
		}
		a.points = points
		native.annos = append(native.annos, a)
	}
	return native.renderPNG()
}

func (e *wlEditor) annoScale(a *anno) float64 {
	if a.strokeScale > 0 {
		return a.strokeScale
	}
	return e.drawScale()
}
