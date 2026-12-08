package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/rajveermalviya/go-wayland/wayland/client"
	wp "github.com/rajveermalviya/go-wayland/wayland/stable/viewporter"
	xdgshell "github.com/rajveermalviya/go-wayland/wayland/stable/xdg-shell"
	xdgoutput "github.com/rajveermalviya/go-wayland/wayland/unstable/xdg-output-v1"
	"golang.org/x/sys/unix"
)

type pinReadyKey struct{}

func pinCmd(ctx context.Context, args []string) error {
	if os.Getenv("GOSHOT_PIN_READY") == "1" {
		ready := os.NewFile(3, "pin-ready")
		defer ready.Close()
		ctx = context.WithValue(ctx, pinReadyKey{}, func() { _, _ = ready.Write([]byte("1")); _ = ready.Close() })
	}
	if len(args) != 1 {
		return fmt.Errorf("usage: goshot pin FILE.png")
	}
	stopState, err := registerPinSession()
	if err != nil {
		return err
	}
	defer stopState()
	var raw []byte
	if args[0] == "-" {
		raw, err = io.ReadAll(io.LimitReader(os.Stdin, portalPNGMaxBytes+1))
		if err == nil && int64(len(raw)) > portalPNGMaxBytes {
			return fmt.Errorf("PNG exceeds %d bytes", portalPNGMaxBytes)
		}
	} else {
		raw, err = readRegularFile(args[0], portalPNGMaxBytes)
	}
	if err != nil {
		return err
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("failed to read PNG: %w", err)
	}
	raw = nil
	return runPin(ctx, img)
}

const (
	pinActCopy = iota
	pinActSave
	pinActRotateLeft
	pinActRotateRight
	pinActOpacityDec
	pinActOpacityInc
	pinActClose
)

type pinMenuItem struct {
	label string
	act   int
	icon  iconKind
}

func pinMenuItems() []pinMenuItem {
	return []pinMenuItem{
		{"Copy · C", pinActCopy, icoCopy},
		{"Save · S", pinActSave, icoSave},
		{"Rotate Left", pinActRotateLeft, icoRotateLeft},
		{"Rotate Right", pinActRotateRight, icoRotateRight},
		{"Opacity −", pinActOpacityDec, icoOpacityDec},
		{"Opacity +", pinActOpacityInc, icoOpacityInc},
		{"Close · Esc", pinActClose, icoClose},
		{"History: Pictures/goshot/pins", -1, icoSave},
	}
}

const (
	pinMenuW       = 210
	pinItemH       = 32
	pinMenuPad     = 6
	pinMenuRadius  = 10
	pinOpacityStep = 0.1
)

type pinBuffer struct {
	buf      *client.Buffer
	pool     *client.ShmPool
	data     []byte
	released bool
	freed    bool
}

func (b *pinBuffer) free() {
	if b.freed {
		return
	}
	b.freed = true
	_ = b.buf.Destroy()
	_ = b.pool.Destroy()
	_ = unix.Munmap(b.data)
}

type pinView struct {
	movePending          bool
	moveSerial           uint32
	moveStart            image.Point
	notice               string
	outputs              []*outputInfo
	viewporter           *wp.Viewporter
	viewport             *wp.Viewport
	logical, desktop     image.Point
	deviceScale, uiScale float64
	original             *image.RGBA
	history              []pinHistoryEntry
	historyIndex         int
	sourceCache          *image.RGBA
	sourceOpaque         bool
	historyInside        bool
	historyScales        []float64
	historyMotionAt      time.Time
	historyMotionPending bool
	display              *client.Display
	shm                  *client.Shm
	seat                 *client.Seat
	pointer              *client.Pointer
	keyboard             *client.Keyboard

	surface *client.Surface
	top     *xdgshell.Toplevel

	w, h     int
	img      *image.RGBA
	frame    *image.RGBA
	pngBytes []byte

	buf      *pinBuffer
	liveBufs map[*pinBuffer]struct{}
	opacity  float64
	lastX    int
	lastY    int

	menuOpen bool
	menuAt   image.Point
	items    []pinMenuItem
	hover    int

	configured        bool
	awaitingConfigure bool
	pendingSize       image.Point
	closed            bool
	dirty             bool

	lastClick  time.Time
	lastClickX int
	lastClickY int
}

func runPin(appCtx context.Context, img image.Image) error {
	d, err := client.Connect("")
	if err != nil {
		return fmt.Errorf("Wayland is not available: %w", err)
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

	rgba := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	p := &pinView{
		display:  d,
		img:      rgba,
		liveBufs: map[*pinBuffer]struct{}{},
		opacity:  1,
		items:    pinMenuItems(),
		hover:    -1,
	}

	defer func() {
		closePinHistory(p.history)
		_ = d.Context().Close()
		for b := range p.liveBufs {
			b.free()
			delete(p.liveBufs, b)
		}
		if p.buf != nil {
			p.buf.free()
		}
	}()

	reg, err := d.GetRegistry()
	if err != nil {
		return err
	}
	var (
		compositor *client.Compositor
		wmBase     *xdgshell.WmBase
	)
	reg.SetGlobalHandler(func(ev client.RegistryGlobalEvent) {
		switch ev.Interface {
		case "wl_compositor":
			if compositor == nil {
				compositor = client.NewCompositor(ctx)
				_ = bindGlobal(ctx, reg, ev.Name, ev.Interface, min32(ev.Version, 4), compositor)
			}
		case "wp_viewporter":
			if p.viewporter == nil {
				p.viewporter = wp.NewViewporter(ctx)
				_ = bindGlobal(ctx, reg, ev.Name, ev.Interface, 1, p.viewporter)
			}
		case "wl_shm":
			if p.shm == nil {
				p.shm = client.NewShm(ctx)
				_ = bindGlobal(ctx, reg, ev.Name, ev.Interface, 1, p.shm)
			}
		case "xdg_wm_base":
			if wmBase == nil {
				wmBase = xdgshell.NewWmBase(ctx)
				_ = bindGlobal(ctx, reg, ev.Name, ev.Interface, min32(ev.Version, 2), wmBase)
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
			oi.output.SetGeometryHandler(func(ev client.OutputGeometryEvent) { oi.setGeometry(int(ev.X), int(ev.Y), ev.Transform) })
			p.outputs = append(p.outputs, oi)
		case "wl_seat":
			if p.seat == nil {
				p.seat = client.NewSeat(ctx)
				_ = bindGlobal(ctx, reg, ev.Name, ev.Interface, min32(ev.Version, 5), p.seat)
				p.seat.SetCapabilitiesHandler(p.onSeatCapabilities)
			}
		}
	})
	if err := displayRoundtrip(d); err != nil {
		return err
	}
	if compositor == nil || p.shm == nil || wmBase == nil {
		return fmt.Errorf("compositor does not support wl_shm/xdg_wm_base")
	}
	wmBase.SetPingHandler(func(ev xdgshell.WmBasePingEvent) { _ = wmBase.Pong(ev.Serial) })
	configureOutputGeometry(outputManager, p.outputs)

	if err := displayRoundtrip(d); err != nil {
		return err
	}
	p.desktop = image.Pt(1280, 800)
	p.deviceScale = 1
	for _, output := range p.outputs {
		if output.w > 0 && output.h > 0 {
			p.deviceScale = output.density()
			p.desktop = output.logicalSize()
			break
		}
	}
	if monitors, err := listMonitors(); err == nil {
		for _, m := range monitors {
			if m.Primary {
				p.desktop = image.Pt(int(m.LogicalW()), int(m.LogicalH()))
				p.deviceScale = m.Scale
				break
			}
		}
	}
	history, historyErr := storePinHistory(filepath.Join(picturesDir(), "goshot", "pins"), rgba)
	if historyErr != nil {
		fmt.Fprintf(os.Stderr, "goshot: pin history: %v\n", historyErr)
	}
	p.history = history
	plan, view := pinWindowPresentation(rgba, p.desktop, p.deviceScale)
	p.original = rgba
	p.img = view
	p.logical = plan.logical
	p.uiScale = plan.scale
	p.w, p.h = plan.buffer.X, plan.buffer.Y
	nb, err := p.newBuffer(p.img)
	if err != nil {
		return err
	}
	p.buf = nb

	surf, err := compositor.CreateSurface()
	if err != nil {
		return err
	}
	p.surface = surf
	if p.viewporter != nil {
		p.viewport, err = p.viewporter.GetViewport(surf)
		if err != nil {
			return err
		}
		_ = p.viewport.SetDestination(int32(p.logical.X), int32(p.logical.Y))
	} else {
		_ = surf.SetBufferScale(int32(p.uiScale))
	}
	xs, err := wmBase.GetXdgSurface(surf)
	if err != nil {
		return err
	}
	top, err := xs.GetToplevel()
	if err != nil {
		return err
	}
	p.top = top
	_ = sendString(ctx, top.ID(), 2, "goshot-pin")
	_ = sendString(ctx, top.ID(), 3, "goshot")
	_ = top.SetMinSize(180, 160)
	_ = top.SetMaxSize(0, 0)
	top.SetConfigureHandler(func(ev xdgshell.ToplevelConfigureEvent) {
		if ev.Width > 0 && ev.Height > 0 {
			p.pendingSize = image.Pt(int(ev.Width), int(ev.Height))
		}
	})
	xs.SetConfigureHandler(func(ev xdgshell.SurfaceConfigureEvent) {
		_ = xs.AckConfigure(ev.Serial)
		first := !p.configured
		p.configured = true
		if p.awaitingConfigure {
			_ = top.SetMinSize(180, 160)
			_ = top.SetMaxSize(0, 0)
			p.awaitingConfigure = false
		}
		if first {
			p.finishPinConfigure()
			p.flush()
		} else {
			p.requestPinFrame()
		}
	})
	top.SetCloseHandler(func(xdgshell.ToplevelCloseEvent) {
		p.closed = true
		_ = p.display.Context().Close()
	})

	_ = surf.Commit()
	for !p.configured {
		if err := d.Context().Dispatch(); err != nil {
			return nil
		}
	}
	p.flush()
	if ready, ok := appCtx.Value(pinReadyKey{}).(func()); ok {
		ready()
	}

	for !p.closed {
		if err := d.Context().Dispatch(); err != nil {
			return nil
		}
	}
	return nil
}

func (p *pinView) onSeatCapabilities(ev client.SeatCapabilitiesEvent) {
	if ev.Capabilities&1 != 0 && p.pointer == nil {
		if pt, err := p.seat.GetPointer(); err == nil {
			p.pointer = pt
			p.setupPointer(pt)
		}
	}
	if ev.Capabilities&2 != 0 && p.keyboard == nil {
		if kb, err := p.seat.GetKeyboard(); err == nil {
			p.keyboard = kb
			p.setupKeyboard(kb)
		}
	}
}

func (p *pinView) setupPointer(pt *client.Pointer) {
	pt.SetEnterHandler(func(ev client.PointerEnterEvent) {
		point := p.point(ev.SurfaceX, ev.SurfaceY)
		p.updateHistoryHover(point)
	})
	pt.SetLeaveHandler(func(client.PointerLeaveEvent) {
		if p.historyInside {
			p.historyInside = false
			p.flush()
		}
		if p.menuOpen && p.hover != -1 {
			p.hover = -1
			p.flushMenu()
		}
	})
	pt.SetMotionHandler(func(ev client.PointerMotionEvent) {
		point := p.point(ev.SurfaceX, ev.SurfaceY)
		x, y := point.X, point.Y
		if p.movePending && (abs(x-p.moveStart.X) > 5 || abs(y-p.moveStart.Y) > 5) {
			p.movePending = false
			p.lastClick = time.Time{}
			if p.seat != nil {
				_ = p.top.Move(p.seat, p.moveSerial)
			}
		}
		if !p.menuOpen {
			p.updateHistoryHover(image.Pt(x, y))
			return
		}
		p.lastX, p.lastY = x, y
		if h := p.itemAt(image.Pt(x, y)); h != p.hover {
			p.hover = h
			p.flushMenu()
		}
	})
	pt.SetButtonHandler(func(ev client.PointerButtonEvent) {
		if ev.State != 1 {
			p.movePending = false
			return
		}
		x, y := p.lastX, p.lastY
		switch ev.Button {
		case 0x111:
			p.menuAt = image.Pt(x, y)
			p.menuOpen = true
			p.hover = p.itemAt(p.menuAt)
			p.flush()
		case 0x110:
			if p.menuOpen {
				i := p.itemAt(image.Pt(x, y))
				if i < 0 {
					p.closeMenu()
					p.flush()
					return
				}
				p.hover = i
				p.runItem(i)
				return
			}
			point := image.Pt(x, y)
			if p.pinCloseHit(point) {
				p.closed = true
				_ = p.display.Context().Close()
				return
			}
			if edge := p.pinResizeEdge(point); edge != 0 && p.seat != nil {
				p.lastClick = time.Time{}
				_ = p.top.Resize(p.seat, ev.Serial, edge)
				return
			}
			area, thumbs := p.pinRects()
			for i, r := range thumbs {
				if image.Pt(x, y).In(r) {
					p.selectHistory(i)
					return
				}
			}
			p.contentPress(image.Pt(x, y), area, time.Now(), ev.Serial)
		}
	})
}

func (p *pinView) setupKeyboard(kb *client.Keyboard) {
	kb.SetKeymapHandler(closeKeymap)
	kb.SetKeyHandler(func(ev client.KeyboardKeyEvent) {
		if ev.State != 1 {
			return
		}
		p.onKey(ev.Key)
	})
}

func (p *pinView) onKey(code uint32) {
	switch code {
	case 1:
		p.closed = true
		if p.display != nil {
			_ = p.display.Context().Close()
		}
	case 46:
		p.copyImage()
	case 31:
		p.saveImage()
	}
}

func (p *pinView) itemHeight() int {
	h := p.dp(pinItemH)
	if n := len(p.items); n > 0 {
		if avail := (p.h - 2*p.dp(pinMenuPad)) / n; avail < h {
			h = avail
		}
	}
	if h < p.dp(18) {
		h = p.dp(18)
	}
	return h
}

func (p *pinView) menuRect() image.Rectangle {
	w, h := p.dp(pinMenuW), p.dp(pinMenuPad)*2+p.itemHeight()*len(p.items)
	if w > p.w {
		w = p.w
	}
	if h > p.h {
		h = p.h
	}
	x, y := p.menuAt.X, p.menuAt.Y
	if x+w > p.w {
		x = p.w - w
	}
	if y+h > p.h {
		y = p.h - h
	}
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	return image.Rect(x, y, x+w, y+h)
}

func (p *pinView) itemAt(pt image.Point) int {
	if !p.menuOpen {
		return -1
	}
	r := p.menuRect()
	if !pt.In(r) {
		return -1
	}
	i := (pt.Y - r.Min.Y - p.dp(pinMenuPad)) / p.itemHeight()
	if i < 0 || i >= len(p.items) {
		return -1
	}
	return i
}

func (p *pinView) closeMenu() {
	p.menuOpen = false
	p.hover = -1
}

func (p *pinView) drawMenu() {
	r := p.menuRect()
	ih := p.itemHeight()
	fillRoundRect(p.frame, r, p.dp(pinMenuRadius), colBar)
	drawRoundRectOutline(p.frame, r, p.dp(pinMenuRadius), colBarBor)
	for i, it := range p.items {
		top := r.Min.Y + p.dp(pinMenuPad) + i*ih
		ir := image.Rect(r.Min.X+p.dp(pinMenuPad), top, r.Max.X-p.dp(pinMenuPad), top+ih)
		if i > 0 && it.act == pinActClose {
			fillRect(p.frame, image.Rect(ir.Min.X+4, top-1, ir.Max.X-4, top), colBarBor)
		}
		if i == p.hover {
			fillRoundRect(p.frame, ir.Inset(1), 6, colHover)
		}
		c := colWhite
		switch {
		case it.act == pinActOpacityInc && p.opacity >= 1:
			c = colorDimText
		case it.act == pinActOpacityDec && p.opacity <= pinOpacityStep:
			c = colorDimText
		}
		textX := ir.Min.X + p.dp(10)
		if iconAssets()[it.icon] != nil {
			sz := p.dp(22)
			if max := ih - p.dp(6); max < sz {
				sz = max
			}
			if sz < p.dp(10) {
				sz = p.dp(10)
			}
			drawIcon(p.frame, it.icon, ir.Min.X+6+sz/2, ir.Min.Y+ih/2, sz, c)
			textX = ir.Min.X + p.dp(10) + sz
		}
		drawText(p.frame, it.label, image.Pt(textX, ir.Min.Y+ih/2+p.dp(5)), c, p.dp(15))
	}
}

var colorDimText = color.RGBA{0x8a, 0x8d, 0x94, 0xff}

func (p *pinView) runItem(i int) {
	if i < 0 || i >= len(p.items) {
		return
	}
	switch p.items[i].act {
	case pinActCopy:
		p.closeMenu()
		p.flush()
		p.copyImage()
	case pinActSave:
		p.closeMenu()
		p.flush()
		p.saveImage()
	case pinActRotateLeft:
		p.rotate(-1)
	case pinActRotateRight:
		p.rotate(1)
	case pinActOpacityDec:
		p.setOpacity(p.opacity - pinOpacityStep)
	case pinActOpacityInc:
		p.setOpacity(p.opacity + pinOpacityStep)
	case pinActClose:
		p.closed = true
		_ = p.display.Context().Close()
	}
}

func (p *pinView) ensurePNG() error {
	if p.pngBytes != nil {
		return nil
	}
	source := p.original
	if source == nil {
		source = p.img
	}
	var err error
	p.pngBytes, err = encodePNG(source)
	return err
}

func (p *pinView) copyImage() {
	if err := p.ensurePNG(); err != nil {
		fmt.Fprintf(os.Stderr, "goshot: encode screenshot: %v\n", err)
		return
	}
	if err := copyPNG(context.Background(), p.pngBytes); err != nil {
		fmt.Fprintf(os.Stderr, "goshot: clipboard: %v\n", err)
		p.notice = "Failed to copy screenshot"
		p.flush()
		return
	}
	if p.notice != "" {
		p.notice = ""
		p.flush()
	}
}

func (p *pinView) saveImage() {
	if err := p.ensurePNG(); err != nil {
		fmt.Fprintf(os.Stderr, "goshot: encode screenshot: %v\n", err)
		return
	}
	dir := picturesDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "goshot: save: %v\n", err)
		p.notice = "Failed to save screenshot"
		p.flush()
		return
	}
	path, err := writeUniqueFile(filepath.Join(dir, "goshot-pin-"+time.Now().Format("20060102-150405")+".png"), p.pngBytes)
	if err != nil {
		fmt.Fprintf(os.Stderr, "goshot: save: %v\n", err)
		p.notice = "Failed to save screenshot"
		p.flush()
		return
	}
	fmt.Fprintf(os.Stderr, "goshot: saved %s\n", path)
	p.notice = "Saved " + path
	p.flush()
}

func (p *pinView) setOpacity(v float64) {
	v = math.Round(v*10) / 10
	if v < pinOpacityStep {
		v = pinOpacityStep
	}
	if v > 1 {
		v = 1
	}
	if v == p.opacity {
		return
	}
	p.opacity = v
	p.flush()
}

func (p *pinView) rotate(dir int) {
	source := p.original
	if source == nil {
		source = p.img
	}
	rot := rotate90(source, dir)
	p.resizePin(rot)
}

func (p *pinView) resizePin(rot *image.RGBA) {
	plan, view := pinWindowPresentation(rot, p.desktop, p.deviceScale)
	nb, err := p.newBuffer(view)
	if err != nil {
		fmt.Fprintf(os.Stderr, "goshot: resize pin: %v\n", err)
		return
	}

	old := p.buf
	p.releaseHistoryFrames()
	p.original = rot
	p.img = view
	p.logical = plan.logical
	p.uiScale = plan.scale
	p.w, p.h = plan.buffer.X, plan.buffer.Y
	p.frame = image.NewRGBA(image.Rect(0, 0, p.w, p.h))
	p.pngBytes = nil
	p.buf = nb
	p.closeMenu()
	if old != nil && old.released {
		old.free()
		delete(p.liveBufs, old)
	}

	_ = p.top.SetMinSize(int32(p.logical.X), int32(p.logical.Y))
	_ = p.top.SetMaxSize(int32(p.logical.X), int32(p.logical.Y))
	if p.viewport != nil {
		_ = p.viewport.SetDestination(int32(p.logical.X), int32(p.logical.Y))
	} else {
		_ = p.surface.SetBufferScale(int32(p.uiScale))
	}
	p.awaitingConfigure = true
	p.flush()
	if old != nil && old.released {
		old.free()
		delete(p.liveBufs, old)
	}
}

func (p *pinView) compose() {
	p.advanceHistoryMotion()
	if p.frame == nil || p.frame.Rect.Dx() != p.w || p.frame.Rect.Dy() != p.h {
		p.frame = image.NewRGBA(image.Rect(0, 0, p.w, p.h))
	}
	p.drawPin()
	if p.notice != "" {
		fillRect(p.frame, image.Rect(0, 0, p.w, p.dp(32)), color.RGBA{25, 26, 29, 255})
		drawText(p.frame, p.notice, image.Pt(p.dp(8), p.dp(23)), colWhite, p.dp(14))
	}
	if p.menuOpen {
		p.drawMenu()
	}
}

func (p *pinView) flush() {
	defer p.scheduleHistoryMotion()
	if p.buf == nil {
		return
	}
	if !p.buf.released {
		p.dirty = true
		return
	}
	p.dirty = false
	p.compose()
	copyARGB(p.buf.data, p.frame, p.opacity)
	p.attachAndCommit()
}

func (p *pinView) flushMenu() {
	if p.buf == nil || !p.menuOpen {
		return
	}
	if !p.buf.released {
		p.dirty = true
		return
	}
	r := p.menuRect().Inset(-2).Intersect(p.frame.Bounds())
	if r.Empty() {
		return
	}
	p.compose()
	copyARGBRect(p.buf.data, p.frame, p.opacity, r)
	_ = p.surface.Attach(p.buf.buf, 0, 0)
	_ = p.surface.DamageBuffer(int32(r.Min.X), int32(r.Min.Y), int32(r.Dx()), int32(r.Dy()))
	_ = p.surface.Commit()
	p.buf.released = false
}

func (p *pinView) attachAndCommit() {
	p.buf.released = false
	_ = p.surface.Attach(p.buf.buf, 0, 0)
	_ = p.surface.DamageBuffer(0, 0, int32(p.w), int32(p.h))
	_ = p.surface.Commit()
}

func (p *pinView) newBuffer(src *image.RGBA) (*pinBuffer, error) {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("invalid pin image size %dx%d", w, h)
	}
	stride := w * 4
	size := stride * h
	fd, err := unix.MemfdCreate("goshot-pin", unix.MFD_CLOEXEC)
	if err != nil {
		return nil, err
	}
	defer unix.Close(fd)
	if err := unix.Ftruncate(fd, int64(size)); err != nil {
		return nil, err
	}
	data, err := unix.Mmap(fd, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return nil, err
	}
	pool, err := p.shm.CreatePool(fd, int32(size))
	if err != nil {
		_ = unix.Munmap(data)
		return nil, err
	}
	buf, err := pool.CreateBuffer(0, int32(w), int32(h), int32(stride), 0)
	if err != nil {
		_ = pool.Destroy()
		_ = unix.Munmap(data)
		return nil, err
	}
	b := &pinBuffer{buf: buf, pool: pool, data: data, released: true}
	if p.liveBufs == nil {
		p.liveBufs = map[*pinBuffer]struct{}{}
	}
	p.liveBufs[b] = struct{}{}
	buf.SetReleaseHandler(func(client.BufferReleaseEvent) {
		b.released = true
		if !b.freed && b != p.buf {
			b.free()
			delete(p.liveBufs, b)
		} else if b == p.buf && p.dirty && !p.closed {
			p.flush()
		}
	})
	return b, nil
}

func copyARGB(dst []byte, src *image.RGBA, opacity float64) {
	copyARGBRect(dst, src, opacity, src.Rect)
}

func copyARGBRect(dst []byte, src *image.RGBA, opacity float64, r image.Rectangle) {
	op := uint32(math.Round(opacity * 255))
	if op > 255 {
		op = 255
	}
	r = r.Intersect(src.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		i := src.PixOffset(r.Min.X, y)
		o := (y-src.Rect.Min.Y)*src.Stride + (r.Min.X-src.Rect.Min.X)*4
		for x := r.Min.X; x < r.Max.X; x++ {
			a := uint32(src.Pix[i+3]) * op / 255
			dst[o] = uint8(uint32(src.Pix[i+2]) * op / 255)
			dst[o+1] = uint8(uint32(src.Pix[i+1]) * op / 255)
			dst[o+2] = uint8(uint32(src.Pix[i]) * op / 255)
			dst[o+3] = uint8(a)
			i += 4
			o += 4
		}
	}
}

func rotate90(src *image.RGBA, dir int) *image.RGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, h, w))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			si := src.PixOffset(src.Rect.Min.X+x, src.Rect.Min.Y+y)
			dx, dy := h-1-y, x
			if dir < 0 {
				dx, dy = y, w-1-x
			}
			di := dst.PixOffset(dx, dy)
			copy(dst.Pix[di:di+4], src.Pix[si:si+4])
		}
	}
	return dst
}

func encodePNG(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, img); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func displayRoundtrip(d *client.Display) error {
	cb, err := d.Sync()
	if err != nil {
		return err
	}
	done := false
	cb.SetDoneHandler(func(client.CallbackDoneEvent) { done = true })
	for !done {
		if err := d.Context().Dispatch(); err != nil {
			return err
		}
	}
	return nil
}

func (p *pinView) closePin() {
	p.movePending = false
	p.closed = true
	if p.display != nil {
		_ = p.display.Context().Close()
	}
}

func (p *pinView) contentPress(point image.Point, area image.Rectangle, now time.Time, serial uint32) {
	if !p.lastClick.IsZero() && now.Sub(p.lastClick) < 400*time.Millisecond && abs(point.X-p.lastClickX) <= 5 && abs(point.Y-p.lastClickY) <= 5 && point.In(area) {
		p.lastClick = time.Time{}
		p.closePin()
		return
	}
	p.lastClick = now
	p.lastClickX, p.lastClickY = point.X, point.Y
	p.movePending = true
	p.moveSerial = serial
	p.moveStart = point
}
