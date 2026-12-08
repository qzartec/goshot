package main

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"sort"
	"time"

	"github.com/rajveermalviya/go-wayland/wayland/client"
	xdgshell "github.com/rajveermalviya/go-wayland/wayland/stable/xdg-shell"
	xdgoutput "github.com/rajveermalviya/go-wayland/wayland/unstable/xdg-output-v1"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/sys/unix"
)

const (
	pickThumbW  = 320
	pickThumbH  = 200
	pickCardPad = 10
	pickGap     = 18
	pickLabelH  = 46
	pickMargin  = 20
)

type monitorPick struct {
	geom  screenGeom
	img   *image.RGBA
	index int
}

type pickCard struct {
	geom  screenGeom
	card  image.Rectangle
	thumb image.Rectangle
	label image.Rectangle
	name  string
	image *image.RGBA
}

func buildPicker(thumbs []*image.RGBA, names []string, geoms []screenGeom, s int) (image.Rectangle, []pickCard) {
	return buildPickerWithin(thumbs, names, geoms, s, image.Pt(4000, 4000))
}

func buildPickerWithin(thumbs []*image.RGBA, names []string, geoms []screenGeom, s int, desktop image.Point) (image.Rectangle, []pickCard) {
	if s < 1 {
		s = 1
	}
	n := len(thumbs)
	if n == 0 || len(geoms) < n {
		return image.Rectangle{}, nil
	}
	thumbW := min(pickThumbW, max(80, desktop.X-2*pickMargin-2*pickCardPad)) * s
	thumbH := thumbW * pickThumbH / pickThumbW
	pad := pickCardPad * s
	gap := pickGap * s
	margin := pickMargin * s
	labelH := pickLabelH * s
	cardW := thumbW + 2*pad
	cardH := pad + thumbH + 8*s + labelH + pad
	cols := min(n, 3, max(1, (desktop.X*s-2*margin+gap)/(cardW+gap)))
	rows := (n + cols - 1) / cols
	win := image.Rect(0, 0,
		2*margin+cols*cardW+(cols-1)*gap,
		min(desktop.Y*s, 2*margin+rows*cardH+(rows-1)*gap))

	cards := make([]pickCard, n)
	for i := range thumbs {
		row, col := i/cols, i%cols
		x := margin + col*(cardW+gap)
		y := margin + row*(cardH+gap)
		card := image.Rect(x, y, x+cardW, y+cardH)
		thumb := image.Rect(x+pad, y+pad, x+pad+thumbW, y+pad+thumbH)
		label := image.Rect(x+pad, thumb.Max.Y+8*s, card.Max.X-pad, thumb.Max.Y+8*s+labelH)
		name := ""
		if i < len(names) {
			name = names[i]
		}
		img := thumbs[i]
		if img == nil {
			img = image.NewRGBA(image.Rect(0, 0, 1, 1))
		}
		cards[i] = pickCard{
			geom:  geoms[i],
			card:  card,
			thumb: thumb,
			label: label,
			name:  name,
			image: fitRGBA(img, thumbW, thumbH),
		}
	}
	return win, cards
}

var (
	pickOrange      = color.RGBA{0xff, 0x8c, 0x00, 0xff}
	pickOrangeHover = color.RGBA{0xff, 0xb3, 0x4d, 0xff}
)

func drawPicker(frame *image.RGBA, cards []pickCard, hover, s int) {
	clear(frame.Pix)
	if s < 1 {
		s = 1
	}
	for i, c := range cards {
		fillRoundRect(frame, c.card, 10*s, color.RGBA{0x22, 0x24, 0x29, 0xff})
		if i == hover {
			drawRoundRectOutline(frame, c.card, 10*s, pickOrangeHover)
			drawRoundRectOutline(frame, c.card.Inset(-s), 10*s+s, pickOrangeHover)
		} else {
			drawRoundRectOutline(frame, c.card, 10*s, colBarBor)
		}

		fillRoundRect(frame, c.thumb, 8*s, color.RGBA{0, 0, 0, 0xff})
		draw.Draw(frame, c.thumb, c.image, image.Point{}, draw.Src)

		bg := color.RGBA{40, 43, 51, 255}
		if i == hover {
			bg = color.RGBA{72, 48, 29, 255}
		}
		fillRoundRect(frame, c.label, 6*s, bg)
		line1 := fmt.Sprintf("Monitor %d", i+1)
		if c.name != "" {
			line1 = fmt.Sprintf("Monitor %d: %s", i+1, c.name)
		}
		drawCenteredText(frame, line1, c.label, c.label.Min.Y+18*s, 14*s, colWhite)
		drawCenteredText(frame, "Click monitor · Space: choose windows · Esc cancels", c.label, c.label.Min.Y+37*s, 11*s, colWhite)
	}
}

func drawCenteredText(dst *image.RGBA, text string, box image.Rectangle, baseline, size int, c color.RGBA) {
	drawTextInBox(dst, text, image.Rect(box.Min.X+4, baseline-size, box.Max.X-4, baseline+max(2, size/4)), c, size, "")
}

func pickerHit(p image.Point, cards []pickCard) int {
	for i, c := range cards {
		if p.In(c.card) {
			return i
		}
	}
	return -1
}

func cropFrame(src image.Image, r image.Rectangle, frameW, frameH int) *image.RGBA {
	b := src.Bounds()
	if frameW <= 0 || frameH <= 0 {
		frameW, frameH = b.Dx(), b.Dy()
	}
	sx := float64(b.Dx()) / float64(frameW)
	sy := float64(b.Dy()) / float64(frameH)
	x0 := int(math.Round(float64(r.Min.X) * sx))
	y0 := int(math.Round(float64(r.Min.Y) * sy))
	x1 := x0 + int(math.Round(float64(r.Dx())*sx))
	y1 := y0 + int(math.Round(float64(r.Dy())*sy))
	sr := image.Rect(x0, y0, x1, y1).Intersect(b)
	if sr.Empty() {
		sr = image.Rect(0, 0, 1, 1).Intersect(b)
	}
	dst := image.NewRGBA(image.Rect(0, 0, sr.Dx(), sr.Dy()))
	draw.Draw(dst, dst.Bounds(), src, sr.Min, draw.Src)
	return dst
}

func fitRGBA(src *image.RGBA, w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.RGBA{0, 0, 0, 0xff}), image.Point{}, draw.Src)
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	if sw <= 0 || sh <= 0 {
		return dst
	}
	dw, dh := w, h
	if sw*h > sh*w {
		dh = int(math.Round(float64(sh) * float64(w) / float64(sw)))
	} else {
		dw = int(math.Round(float64(sw) * float64(h) / float64(sh)))
	}
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	x, y := (w-dw)/2, (h-dh)/2
	xdraw.CatmullRom.Scale(dst, image.Rect(x, y, x+dw, y+dh), src, src.Bounds(), draw.Src, nil)
	return dst
}

type monitorPicker struct {
	idle        idleClock
	idleWarning string
	display     *client.Display
	surface     *client.Surface
	top         *xdgshell.Toplevel
	buf         *client.Buffer
	pointer     *client.Pointer
	keyboard    *client.Keyboard

	frame    *image.RGBA
	data     []byte
	cards    []pickCard
	scale    int
	hover    int
	selected int
	lastX    int
	lastY    int
	scroll   int

	released   bool
	dirty      bool
	configured bool
	closed     bool
}

func pickMonitor(appCtx context.Context, img image.Image) (*monitorPick, error) {
	setCaptureMode(appCtx, "picker")
	d, err := client.Connect("")
	if err != nil {
		return nil, fmt.Errorf("monitor selection is unavailable")
	}
	defer d.Context().Close()
	ctx := d.Context()
	d.SetDeleteIdHandler(func(ev client.DisplayDeleteIdEvent) {
		if proxy := ctx.GetProxy(ev.Id); proxy != nil {
			ctx.Unregister(proxy)
		}
	})
	var outputManager *xdgoutput.OutputManager

	stop, exited := make(chan struct{}), make(chan struct{})
	defer func() { close(stop); <-exited }()
	go func() {
		defer close(exited)
		select {
		case <-appCtx.Done():
			_ = d.Context().Close()
		case <-stop:
		}
	}()

	reg, err := d.GetRegistry()
	if err != nil {
		return nil, fmt.Errorf("monitor selection is unavailable")
	}
	p := &monitorPicker{display: d, scale: 1, hover: -1, selected: -1, released: true}
	var (
		compositor *client.Compositor
		shm        *client.Shm
		wmBase     *xdgshell.WmBase
		seat       *client.Seat
		outputs    []*outputInfo
	)
	reg.SetGlobalHandler(func(ev client.RegistryGlobalEvent) {
		switch ev.Interface {
		case "wl_compositor":
			if compositor == nil {
				compositor = client.NewCompositor(ctx)
				_ = bindGlobal(ctx, reg, ev.Name, ev.Interface, min32(ev.Version, 4), compositor)
			}
		case "wl_shm":
			if shm == nil {
				shm = client.NewShm(ctx)
				_ = bindGlobal(ctx, reg, ev.Name, ev.Interface, 1, shm)
			}
		case "xdg_wm_base":
			if wmBase == nil {
				wmBase = xdgshell.NewWmBase(ctx)
				_ = bindGlobal(ctx, reg, ev.Name, ev.Interface, min32(ev.Version, 2), wmBase)
			}
		case "wl_seat":
			if seat == nil {
				seat = client.NewSeat(ctx)
				_ = bindGlobal(ctx, reg, ev.Name, ev.Interface, min32(ev.Version, 5), seat)
				seat.SetCapabilitiesHandler(func(ev client.SeatCapabilitiesEvent) {
					if ev.Capabilities&1 != 0 && p.pointer == nil {
						if pt, err := seat.GetPointer(); err == nil {
							p.pointer = pt
							p.setupPointer(pt)
						}
					}
					if ev.Capabilities&2 != 0 && p.keyboard == nil {
						if kb, err := seat.GetKeyboard(); err == nil {
							p.keyboard = kb
							p.setupKeyboard(kb)
						}
					}
				})
			}
		case "zxdg_output_manager_v1":
			outputManager = xdgoutput.NewOutputManager(ctx)
			_ = bindGlobal(ctx, reg, ev.Name, ev.Interface, min32(ev.Version, 3), outputManager)
		case "wl_output":
			oi := &outputInfo{output: client.NewOutput(ctx), scale: 1}
			_ = bindGlobal(ctx, reg, ev.Name, ev.Interface, min32(ev.Version, 4), oi.output)
			outputNameHandler(oi)
			oi.output.SetModeHandler(func(ev client.OutputModeEvent) {
				if ev.Flags&1 != 0 {
					oi.setMode(int(ev.Width), int(ev.Height))
				}
			})
			oi.output.SetScaleHandler(func(ev client.OutputScaleEvent) {
				if ev.Factor > 0 {
					oi.scale = int(ev.Factor)
				}
			})
			oi.output.SetGeometryHandler(func(ev client.OutputGeometryEvent) {
				oi.setGeometry(int(ev.X), int(ev.Y), ev.Transform)
			})
			outputs = append(outputs, oi)
		}
	})
	if err := displayRoundtrip(d); err != nil {
		if appCtx.Err() != nil {
			return nil, appCtx.Err()
		}
		return nil, fmt.Errorf("monitor selection is unavailable")
	}
	if compositor == nil || shm == nil || wmBase == nil {
		return nil, fmt.Errorf("monitor selection is unavailable")
	}
	if seat == nil {
		return nil, fmt.Errorf("monitor selection is unavailable")
	}
	wmBase.SetPingHandler(func(ev xdgshell.WmBasePingEvent) { _ = wmBase.Pong(ev.Serial) })
	configureOutputGeometry(outputManager, outputs)

	if err := displayRoundtrip(d); err != nil {
		if appCtx.Err() != nil {
			return nil, appCtx.Err()
		}
		return nil, fmt.Errorf("monitor selection is unavailable")
	}
	if p.pointer == nil {
		return nil, fmt.Errorf("monitor selection is unavailable")
	}

	valid := make([]*outputInfo, 0, len(outputs))
	for _, oi := range outputs {
		if oi.w > 0 && oi.h > 0 {
			if oi.scale < 1 {
				oi.scale = 1
			}
			valid = append(valid, oi)
		}
	}
	if len(valid) < 2 {
		return nil, nil
	}
	sort.SliceStable(valid, func(i, j int) bool {
		if valid[i].x != valid[j].x {
			return valid[i].x < valid[j].x
		}
		return valid[i].y < valid[j].y
	})
	geoms := make([]screenGeom, len(valid))
	for i, oi := range valid {
		geoms[i] = screenGeom{Name: oi.name, W: oi.w, H: oi.h, Scale: oi.scale, X: oi.x, Y: oi.y}
		if oi.scale > p.scale {
			p.scale = oi.scale
		}
	}

	var (
		thumbs    []*image.RGBA
		names     []string
		cardGeoms []screenGeom
		indices   []int
		cropAt    func(int) *image.RGBA
	)
	if ms, err := listMonitors(); err == nil && len(ms) >= 2 {
		lay := layoutOf(ms)
		for _, m := range ms {
			idx := matchOutputIndex(valid, m)
			if idx < 0 || idx >= len(valid) {
				return nil, fmt.Errorf("monitor selection is unavailable")
			}
			thumbs = append(thumbs, toRGBA(cropToMonitor(img, m, lay)))
			names = append(names, fmt.Sprintf("%s (%dx%d)", m.Connector, m.W, m.H))
			oi := valid[idx]
			cardGeoms = append(cardGeoms, screenGeom{Name: oi.name, W: oi.w, H: oi.h, Scale: oi.scale, X: oi.x, Y: oi.y})
			indices = append(indices, idx)
		}
		cropAt = func(i int) *image.RGBA {
			return toRGBA(cropToMonitor(img, ms[i], lay))
		}
	} else {
		ms := outputMonitors(valid)
		lay := layoutOf(ms)
		fallbackNames := pickerNames(valid)
		for i := range geoms {
			thumbs = append(thumbs, toRGBA(cropToMonitor(img, ms[i], lay)))
			names = append(names, fallbackNames[i])
			cardGeoms = append(cardGeoms, geoms[i])
			indices = append(indices, i)
		}
		cropAt = func(i int) *image.RGBA { return toRGBA(cropToMonitor(img, ms[i], lay)) }
	}

	desktop := image.Pt(1400, 900)
	for _, output := range valid {
		desktop.X = min(desktop.X, max(240, output.logicalSize().X-64))
		desktop.Y = min(desktop.Y, max(240, output.logicalSize().Y-96))
	}
	win, cards := buildPickerWithin(thumbs, names, cardGeoms, p.scale, desktop)
	thumbs = nil
	if len(cards) < 2 {
		return nil, fmt.Errorf("monitor selection is unavailable")
	}
	p.cards = cards
	p.frame = image.NewRGBA(win)

	surf, err := compositor.CreateSurface()
	if err != nil {
		return nil, fmt.Errorf("monitor selection is unavailable")
	}
	p.surface = surf
	if p.scale > 1 {
		_ = surf.SetBufferScale(int32(p.scale))
	}
	xs, err := wmBase.GetXdgSurface(surf)
	if err != nil {
		return nil, fmt.Errorf("monitor selection is unavailable")
	}
	top, err := xs.GetToplevel()
	if err != nil {
		return nil, fmt.Errorf("monitor selection is unavailable")
	}
	p.top = top
	_ = sendString(ctx, top.ID(), 2, "goshot - select monitor")
	_ = sendString(ctx, top.ID(), 3, "goshot")
	_ = top.SetMinSize(int32(win.Dx()/p.scale), int32(win.Dy()/p.scale))
	_ = top.SetMaxSize(int32(win.Dx()/p.scale), int32(win.Dy()/p.scale))
	xs.SetConfigureHandler(func(ev xdgshell.SurfaceConfigureEvent) {
		_ = xs.AckConfigure(ev.Serial)
		p.configured = true
	})
	top.SetCloseHandler(func(xdgshell.ToplevelCloseEvent) {
		p.selected = -1
		p.closed = true
		p.closeDisplay()
	})

	_ = surf.Commit()
	for !p.configured {
		if err := d.Context().Dispatch(); err != nil {
			if appCtx.Err() != nil {
				return nil, appCtx.Err()
			}
			if p.closed {
				return nil, ErrCancelled
			}
			return nil, fmt.Errorf("monitor selection is unavailable")
		}
	}
	if err := p.createBuffer(shm, win.Dx(), win.Dy()); err != nil {
		return nil, fmt.Errorf("monitor selection is unavailable")
	}
	defer unix.Munmap(p.data)
	p.redraw()
	clockHost := &wlEditor{display: d}
	d.SetDeleteIdHandler(clockHost.deletedID)
	defer func() {
		clockHost.done = true
		for timer := range clockHost.timers {
			timer.Stop()
		}
	}()
	p.idle.reset(time.Now())
	var tick func()
	tick = func() {
		if p.closed {
			return
		}
		p.idleTick(time.Now())
		if p.closed {
			return
		}
		clockHost.after(time.Second, tick)
	}
	clockHost.after(time.Second, tick)

	for !p.closed {
		if err := d.Context().Dispatch(); err != nil {
			break
		}
	}
	if p.selected == -2 {
		return nil, errChooseWindow
	}
	if p.selected < 0 {
		if appCtx.Err() != nil {
			return nil, appCtx.Err()
		}
		if p.closed {
			return nil, ErrCancelled
		}
		return nil, fmt.Errorf("monitor selection is unavailable")
	}
	sel := p.selected
	return &monitorPick{geom: cardGeoms[sel], img: cropAt(sel), index: indices[sel]}, nil
}

func pickerNames(valid []*outputInfo) []string {
	names := make([]string, len(valid))
	for i, o := range valid {
		names[i] = o.name
		if names[i] == "" {
			names[i] = fmt.Sprintf("Monitor %d", i+1)
		}
	}
	return names
}

func toRGBA(src image.Image) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}

func matchOutputIndex(valid []*outputInfo, m Monitor) int {
	for i, oi := range valid {
		if oi.name != "" && oi.name == m.Connector {
			return i
		}
	}
	for i, oi := range valid {
		if oi.x == int(m.X) && oi.y == int(m.Y) && oi.w == int(m.W) && oi.h == int(m.H) {
			return i
		}
	}
	match := -1
	for i, oi := range valid {
		if oi.w == int(m.W) && oi.h == int(m.H) {
			if match >= 0 {
				return -1
			}
			match = i
		}
	}
	return match
}

func (p *monitorPicker) createBuffer(shm *client.Shm, w, h int) error {
	size := w * h * 4
	fd, err := unix.MemfdCreate("goshot-monitors", unix.MFD_CLOEXEC)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if err := unix.Ftruncate(fd, int64(size)); err != nil {
		return err
	}
	data, err := unix.Mmap(fd, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return err
	}
	pool, err := shm.CreatePool(fd, int32(size))
	if err != nil {
		_ = unix.Munmap(data)
		return err
	}
	buf, err := pool.CreateBuffer(0, int32(w), int32(h), int32(w*4), 0)
	if err != nil {
		_ = pool.Destroy()
		_ = unix.Munmap(data)
		return err
	}
	_ = pool.Destroy()
	p.buf = buf
	p.data = data
	buf.SetReleaseHandler(func(client.BufferReleaseEvent) {
		p.released = true
		if p.dirty && !p.closed {
			p.redraw()
		}
	})
	return nil
}

func (p *monitorPicker) redraw() {
	if p.buf == nil {
		return
	}
	if !p.released {
		p.dirty = true
		return
	}
	shifted := append([]pickCard(nil), p.cards...)
	for i := range shifted {
		delta := image.Pt(0, -p.scroll)
		shifted[i].card = shifted[i].card.Add(delta)
		shifted[i].thumb = shifted[i].thumb.Add(delta)
		shifted[i].label = shifted[i].label.Add(delta)
	}
	drawPicker(p.frame, shifted, p.hover, p.scale)
	if p.idleWarning != "" {
		drawText(p.frame, p.idleWarning, image.Pt(12*p.scale, 24*p.scale), colWhite, 14*p.scale)
	}
	copyARGB(p.data, p.frame, 1)
	_ = p.surface.Attach(p.buf, 0, 0)
	_ = p.surface.DamageBuffer(0, 0, int32(p.frame.Rect.Dx()), int32(p.frame.Rect.Dy()))
	_ = p.surface.Commit()
	p.released = false
	p.dirty = false
}

func (p *monitorPicker) setupPointer(pt *client.Pointer) {
	pt.SetAxisHandler(func(ev client.PointerAxisEvent) {
		p.idleInput(time.Now())
		if ev.Axis == 0 {
			p.scrollBy(int(ev.Value * float64(p.scale) * 3))
		}
	})
	toPhysical := func(ev client.PointerMotionEvent) (int, int) {
		return int(ev.SurfaceX * float64(p.scale)), int(ev.SurfaceY * float64(p.scale))
	}
	pt.SetEnterHandler(func(ev client.PointerEnterEvent) {
		p.lastX = int(ev.SurfaceX * float64(p.scale))
		p.lastY = int(ev.SurfaceY * float64(p.scale))
	})
	pt.SetLeaveHandler(func(client.PointerLeaveEvent) {
		if p.hover != -1 {
			p.hover = -1
			p.redraw()
		}
	})
	pt.SetMotionHandler(func(ev client.PointerMotionEvent) {
		p.idleInput(time.Now())
		x, y := toPhysical(ev)
		p.lastX, p.lastY = x, y
		if h := pickerHit(image.Pt(x, y+p.scroll), p.cards); h != p.hover {
			p.hover = h
			p.redraw()
		}
	})
	pt.SetButtonHandler(func(ev client.PointerButtonEvent) { p.onButton(ev.Button, ev.State) })
}

func (p *monitorPicker) setupKeyboard(kb *client.Keyboard) {
	kb.SetKeymapHandler(closeKeymap)
	kb.SetKeyHandler(func(ev client.KeyboardKeyEvent) {
		p.idleInput(time.Now())
		if ev.State != 1 {
			return
		}
		p.onKey(ev.Key)
	})
}

func (p *monitorPicker) onKey(code uint32) {
	switch code {
	case 103, 105:
		p.selectCard(-1)
	case 108, 106:
		p.selectCard(1)
	case 104:
		if p.frame != nil {
			p.scrollBy(-p.frame.Bounds().Dy() / 2)
		}
	case 109:
		if p.frame != nil {
			p.scrollBy(p.frame.Bounds().Dy() / 2)
		}
	case 57:
		p.selected = -2
		p.closed = true
		p.closeDisplay()
	case 1:
		p.cancel()
	case 28:
		if p.hover >= 0 {
			p.selected = p.hover
			p.closed = true
			p.closeDisplay()
		}
	}
}

func (p *monitorPicker) cancel() {
	p.selected = -1
	p.closed = true
	p.closeDisplay()
}

func (p *monitorPicker) scrollBy(delta int) {
	if p.frame == nil {
		return
	}
	limit := 0
	for _, card := range p.cards {
		limit = max(limit, card.card.Max.Y+pickMargin*p.scale-p.frame.Bounds().Dy())
	}
	p.scroll = clampInt(p.scroll+delta, 0, limit)
	p.redraw()
}

func (p *monitorPicker) selectCard(delta int) {
	if len(p.cards) == 0 {
		return
	}
	if p.hover < 0 {
		p.hover = 0
	} else {
		p.hover = (p.hover + delta + len(p.cards)) % len(p.cards)
	}
	if p.frame == nil {
		return
	}
	r := p.cards[p.hover].card
	if r.Min.Y < p.scroll {
		p.scrollBy(r.Min.Y - p.scroll)
	} else if r.Max.Y > p.scroll+p.frame.Bounds().Dy() {
		p.scrollBy(r.Max.Y - p.scroll - p.frame.Bounds().Dy())
	} else {
		p.redraw()
	}
}

func (p *monitorPicker) closeDisplay() {
	if p.display != nil {
		_ = p.display.Context().Close()
	}
}

func (p *monitorPicker) idleInput(now time.Time) {
	p.idle.reset(now)
	if p.idleWarning != "" {
		p.idleWarning = ""
		p.redraw()
	}
}

func (p *monitorPicker) onButton(button, state uint32) {
	p.idleInput(time.Now())
	if state != 1 {
		return
	}
	if button == 0x111 {
		return
	}
	if button != 0x110 {
		return
	}
	if i := pickerHit(image.Pt(p.lastX, p.lastY+p.scroll), p.cards); i >= 0 {
		p.selected = i
		p.closed = true
		p.closeDisplay()
		return
	}
}

func (p *monitorPicker) idleTick(now time.Time) {
	remaining := p.idle.advance(now, false)
	if remaining == 0 {
		p.cancel()
		return
	}
	warning := idleCountdown(remaining)
	if warning != p.idleWarning {
		p.idleWarning = warning
		p.redraw()
	}
}
