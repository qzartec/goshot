package main

import (
	"github.com/rajveermalviya/go-wayland/wayland/client"
	xdgoutput "github.com/rajveermalviya/go-wayland/wayland/unstable/xdg-output-v1"
	"image"
	"math"
)

func configureOutputGeometry(manager *xdgoutput.OutputManager, outputs []*outputInfo) {
	if manager == nil {
		return
	}
	for _, o := range outputs {
		out, err := manager.GetXdgOutput(o.output)
		if err != nil {
			continue
		}
		out.SetLogicalPositionHandler(func(ev xdgoutput.OutputLogicalPositionEvent) { o.x, o.y = int(ev.X), int(ev.Y) })
		out.SetLogicalSizeHandler(func(ev xdgoutput.OutputLogicalSizeEvent) {
			if ev.Width > 0 && ev.Height > 0 {
				o.logical = image.Pt(int(ev.Width), int(ev.Height))
			}
		})
		out.SetNameHandler(func(ev xdgoutput.OutputNameEvent) { o.name = ev.Name })
	}
}
func (o *outputInfo) logicalSize() image.Point {
	if o.logical.X > 0 && o.logical.Y > 0 {
		return o.logical
	}
	return image.Pt(o.w/max(1, o.scale), o.h/max(1, o.scale))
}
func (o *outputInfo) monitor() Monitor {
	scale := float64(max(1, o.scale))
	if o.logical.X > 0 {
		scale = float64(o.w) / float64(o.logical.X)
	}
	return Monitor{Connector: o.name, X: int32(o.x), Y: int32(o.y), W: int32(o.w), H: int32(o.h), Scale: scale}
}
func outputMonitors(outputs []*outputInfo) []Monitor {
	var result []Monitor
	for _, o := range outputs {
		if o.w > 0 && o.h > 0 {
			result = append(result, o.monitor())
		}
	}
	return result
}
func (e *wlEditor) selectedOutputScale(o *outputInfo) {
	if o == nil {
		return
	}
	logical := o.logicalSize()
	if logical.X > 0 && e.viewporter != nil {
		e.uiScale = float64(e.w) / float64(logical.X)
	}
}
func (o *outputInfo) density() float64 {
	m := o.monitor()
	return math.Max(1, m.Scale)
}

func outputNameHandler(o *outputInfo) {
	o.output.SetNameHandler(func(ev client.OutputNameEvent) { o.name = ev.Name })
}
