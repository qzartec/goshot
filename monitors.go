package main

import (
	"context"
	"fmt"
	"image"
	"image/draw"
	"math"
	"sort"
	"time"

	"github.com/godbus/dbus/v5"
)

type Monitor struct {
	Index     int
	Connector string
	X, Y      int32
	W, H      int32
	Scale     float64
	Primary   bool
}

func (m Monitor) LogicalW() int32 { return int32(math.Round(float64(m.W) / m.Scale)) }
func (m Monitor) LogicalH() int32 { return int32(math.Round(float64(m.H) / m.Scale)) }

type monitorSpec struct {
	Connector string
	Vendor    string
	Product   string
	Serial    string
}

type logicalMonitor struct {
	X          int32
	Y          int32
	Scale      float64
	Transform  uint32
	Primary    bool
	Monitors   []monitorSpec
	Properties map[string]dbus.Variant
}

type modeInfo struct {
	ID              string
	Width           int32
	Height          int32
	Refresh         float64
	PreferredScale  float64
	SupportedScales []float64
	Properties      map[string]dbus.Variant
}

type monitorInfo struct {
	Spec       monitorSpec
	Modes      []modeInfo
	Properties map[string]dbus.Variant
}

type layout struct {
	X, Y, W, H int32
	Scale      float64
}

func listMonitors() ([]Monitor, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	obj := conn.Object("org.gnome.Mutter.DisplayConfig", "/org/gnome/Mutter/DisplayConfig")
	var (
		serial  uint32
		raw     []monitorInfo
		logical []logicalMonitor
		props   map[string]dbus.Variant
	)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	call := obj.CallWithContext(ctx, "org.gnome.Mutter.DisplayConfig.GetCurrentState", 0)
	if call.Err != nil {
		return nil, fmt.Errorf("GetCurrentState: %w", call.Err)
	}
	if err := dbus.Store(call.Body, &serial, &raw, &logical, &props); err != nil {
		return nil, fmt.Errorf("failed to parse the monitor layout: %w", err)
	}
	if len(logical) == 0 {
		return nil, fmt.Errorf("Mutter returned no logical monitors")
	}

	out := make([]Monitor, 0, len(logical))
	for i, lm := range logical {
		name := "?"
		if len(lm.Monitors) > 0 {
			name = lm.Monitors[0].Connector
		}
		var w, h int32
		if m, ok := findPhysical(raw, name); ok {
			w, h = m.w, m.h
		}
		if lw, ok := variantInt(lm.Properties, "width"); ok && w == 0 {
			w = int32(lw)
		}
		if lh, ok := variantInt(lm.Properties, "height"); ok && h == 0 {
			h = int32(lh)
		}
		if lm.Transform%2 == 1 {
			w, h = h, w
		}
		if w <= 0 || h <= 0 || lm.Scale <= 0 || math.IsNaN(lm.Scale) || math.IsInf(lm.Scale, 0) {
			return nil, fmt.Errorf("invalid monitor geometry for %s", name)
		}
		out = append(out, Monitor{
			Index:     i + 1,
			Connector: name,
			X:         lm.X,
			Y:         lm.Y,
			W:         w,
			H:         h,
			Scale:     lm.Scale,
			Primary:   lm.Primary,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].X != out[j].X {
			return out[i].X < out[j].X
		}
		return out[i].Y < out[j].Y
	})
	for i := range out {
		out[i].Index = i + 1
	}
	return out, nil
}

type physMode struct{ w, h int32 }

func findPhysical(raw []monitorInfo, connector string) (physMode, bool) {
	for _, mon := range raw {
		if mon.Spec.Connector != connector || len(mon.Modes) == 0 {
			continue
		}
		var best physMode
		found := false
		for _, mode := range mon.Modes {
			if v, ok := mode.Properties["is-current"]; ok {
				if cur, _ := v.Value().(bool); cur {
					return physMode{w: mode.Width, h: mode.Height}, true
				}
			}
			if !found {
				best, found = physMode{w: mode.Width, h: mode.Height}, true
			}
		}
		if found {
			return best, true
		}
	}
	return physMode{}, false
}

func variantInt(m map[string]dbus.Variant, key string) (int64, bool) {
	if m == nil {
		return 0, false
	}
	v, ok := m[key]
	if !ok {
		return 0, false
	}
	if n, ok := v.Value().(int32); ok {
		return int64(n), true
	}
	return 0, false
}

func layoutOf(ms []Monitor) layout {
	if len(ms) == 0 {
		return layout{}
	}
	scale := ms[0].Scale
	if scale < 1 {
		scale = 1
	}
	for _, m := range ms[1:] {
		if m.Scale > scale {
			scale = m.Scale
		}
	}
	minX, minY := ms[0].X, ms[0].Y
	for _, m := range ms[1:] {
		if m.X < minX {
			minX = m.X
		}
		if m.Y < minY {
			minY = m.Y
		}
	}
	var maxX, maxY int32
	for _, m := range ms {
		x := int32(math.Round(float64(m.X-minX) * scale))
		y := int32(math.Round(float64(m.Y-minY) * scale))
		w := int32(math.Round(float64(m.LogicalW()) * scale))
		h := int32(math.Round(float64(m.LogicalH()) * scale))
		if x+w > maxX {
			maxX = x + w
		}
		if y+h > maxY {
			maxY = y + h
		}
	}
	return layout{X: minX, Y: minY, W: maxX, H: maxY, Scale: scale}
}

func cropToMonitor(img image.Image, m Monitor, bounds layout) image.Image {
	b := img.Bounds()
	if bounds.W <= 0 || bounds.H <= 0 {
		return img
	}
	sx := float64(b.Dx()) / float64(bounds.W)
	sy := float64(b.Dy()) / float64(bounds.H)
	scale := bounds.Scale
	if scale < 1 {
		scale = 1
	}

	x0 := b.Min.X + int(math.Round(float64(m.X-bounds.X)*scale*sx))
	y0 := b.Min.Y + int(math.Round(float64(m.Y-bounds.Y)*scale*sy))
	x1 := x0 + int(math.Round(float64(m.LogicalW())*scale*sx))
	y1 := y0 + int(math.Round(float64(m.LogicalH())*scale*sy))

	r := image.Rect(x0, y0, x1, y1).Intersect(b)
	if r.Empty() {
		return img
	}
	dst := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(dst, dst.Bounds(), img, r.Min, draw.Src)
	return dst
}

func monitorsCmd(args []string) error {
	ms, err := listMonitors()
	if err != nil {
		return fmt.Errorf("monitor layout is only available in GNOME (Mutter): %w", err)
	}
	fmt.Printf("%-2s %-10s %-26s %-8s %s\n", "#", "monitor", "geometry", "scale", "primary")
	for _, m := range ms {
		primary := ""
		if m.Primary {
			primary = "yes"
		}
		fmt.Printf("%-2d %-10s %dx%d+%d+%d  (logical %dx%d)  %-8.2f %s\n",
			m.Index, m.Connector, m.W, m.H, m.X, m.Y, m.LogicalW(), m.LogicalH(), m.Scale, primary)
	}
	l := layoutOf(ms)
	fmt.Printf("\ntotal area: %dx%d+%d+%d (physical pixels, scale %.1f)\n", l.W, l.H, l.X, l.Y, l.Scale)
	return nil
}

func (o *outputInfo) setMode(w, h int) {
	if o.transform%2 != 0 {
		w, h = h, w
	}
	o.w, o.h = w, h
}

func (o *outputInfo) setGeometry(x, y int, transform int32) {
	if o.transform%2 != transform%2 {
		o.w, o.h = o.h, o.w
	}
	o.x, o.y, o.transform = x, y, transform
}
