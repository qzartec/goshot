package main

import (
	"github.com/rajveermalviya/go-wayland/wayland/client"
	"golang.org/x/sys/unix"
	"image"
	"image/color"
)

type cursorProxy struct{ client.BaseProxy }

func (c *cursorProxy) Dispatch(uint32, int, []byte) {}
func wireWords(ctx *client.Context, id uint32, opcode uint16, words ...uint32) error {
	data := make([]byte, 8+4*len(words))
	client.PutUint32(data, id)
	client.PutUint32(data[4:], uint32(len(data))<<16|uint32(opcode))
	for i, w := range words {
		client.PutUint32(data[8+4*i:], w)
	}
	return ctx.WriteMsg(data, nil)
}

type fallbackCursor struct {
	surface *client.Surface
	buffer  *client.Buffer
	data    []byte
	hotspot image.Point
}

func (e *wlEditor) cursorShape(p image.Point) uint32 {
	if e.ocrPreview != nil {
		if p.In(e.ocrPreviewCopyButton()) || p.In(e.ocrPreviewCloseButton()) {
			return 4
		}
		if p.In(e.ocrPreviewBox()) || e.ocrPreview.dragging {
			return 9
		}
		return 1
	}
	if e.colorPalette != nil {
		if p.In(e.colorPaletteLayout().input) {
			return 9
		}
		return 1
	}
	if e.pickingColor {
		return 8
	}
	if _, ok := e.buttonAt(p); ok {
		return 4
	}
	if e.toolMenu && p.In(e.toolMenuLayout().panel) {
		return 1
	}
	if h := e.hitHandle(p); h >= 0 {
		return []uint32{29, 27, 28, 26, 29, 27, 28, 26}[h]
	}
	if e.sel.Empty() || !p.In(e.sel) {
		return 8
	}
	if e.tool == ToolText {
		return 9
	}
	if e.tool == ToolSelect || e.tool == ToolMove {
		return 13
	}
	return 8
}
func (e *wlEditor) updateCursor() {
	if e.pointer == nil || e.cursorSerial == 0 {
		return
	}
	shape := e.cursorShape(image.Pt(e.lastX, e.lastY))
	if shape == e.cursorCurrent {
		return
	}
	e.cursorCurrent = shape
	if e.cursorManager != nil {
		if e.cursorDevice == nil {
			dev := &cursorProxy{}
			e.display.Context().Register(dev)
			if wireWords(e.display.Context(), e.cursorManager.ID(), 1, dev.ID(), e.pointer.ID()) != nil {
				e.display.Context().Unregister(dev)
				e.cursorCurrent = 0
				return
			}
			e.cursorDevice = dev
		}
		_ = wireWords(e.display.Context(), e.cursorDevice.ID(), 1, e.cursorSerial, shape)
		return
	}
	scale := max(1, e.scale)
	key := [2]int{int(shape), scale}
	if e.cursorFallback == nil {
		e.cursorFallback = map[[2]int]*fallbackCursor{}
	}
	c := e.cursorFallback[key]
	if c == nil {
		c = e.makeCursor(shape, scale)
		if c == nil {
			return
		}
		e.cursorFallback[key] = c
	}
	_ = e.pointer.SetCursor(e.cursorSerial, c.surface, int32(c.hotspot.X), int32(c.hotspot.Y))
}
func (e *wlEditor) makeCursor(shape uint32, scale int) *fallbackCursor {
	if e.compositor == nil || e.shm == nil {
		return nil
	}
	n := 28 * scale
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	center := image.Pt(n/2, n/2)
	white, black := color.RGBA{255, 255, 255, 255}, color.RGBA{0, 0, 0, 255}
	line := func(a, b image.Point) { drawLine(img, a, b, 4*scale, black); drawLine(img, a, b, 2*scale, white) }
	if shape == 1 || shape == 4 {
		line(image.Pt(3*scale, 3*scale), image.Pt(3*scale, 22*scale))
		line(image.Pt(3*scale, 3*scale), image.Pt(18*scale, 17*scale))
		line(image.Pt(3*scale, 22*scale), image.Pt(9*scale, 16*scale))
		center = image.Pt(3*scale, 3*scale)
	} else if shape == 9 {
		line(image.Pt(n/2, 4*scale), image.Pt(n/2, n-4*scale))
		line(image.Pt(9*scale, 4*scale), image.Pt(19*scale, 4*scale))
		line(image.Pt(9*scale, n-4*scale), image.Pt(19*scale, n-4*scale))
	} else {
		delta := image.Pt(9*scale, 0)
		switch shape {
		case 27:
			delta = image.Pt(0, 9*scale)
		case 28:
			delta = image.Pt(8*scale, -8*scale)
		case 29:
			delta = image.Pt(8*scale, 8*scale)
		}
		line(center.Sub(delta), center.Add(delta))
		if shape == 8 || shape == 13 {
			line(image.Pt(n/2, 4*scale), image.Pt(n/2, n-4*scale))
		}
		if shape >= 26 && shape <= 29 {
			for _, sign := range []int{-1, 1} {
				tip := center.Add(delta.Mul(sign))
				v := delta.Mul(sign)
				a := image.Pt(-v.Y, v.X)
				base := tip.Sub(v.Div(3))
				line(tip, base.Add(a.Div(3)))
				line(tip, base.Sub(a.Div(3)))
			}
		}
	}
	size := n * n * 4
	fd, err := unix.MemfdCreate("goshot-cursor", unix.MFD_CLOEXEC)
	if err != nil {
		return nil
	}
	defer unix.Close(fd)
	if unix.Ftruncate(fd, int64(size)) != nil {
		return nil
	}
	data, err := unix.Mmap(fd, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return nil
	}
	fail := func() *fallbackCursor { _ = unix.Munmap(data); return nil }
	copyARGB(data, img, 1)
	pool, err := e.shm.CreatePool(fd, int32(size))
	if err != nil {
		return fail()
	}
	defer pool.Destroy()
	buffer, err := pool.CreateBuffer(0, int32(n), int32(n), int32(n*4), 0)
	if err != nil {
		return fail()
	}
	surface, err := e.compositor.CreateSurface()
	if err != nil {
		_ = buffer.Destroy()
		return fail()
	}
	_ = surface.SetBufferScale(int32(scale))
	_ = surface.Attach(buffer, 0, 0)
	_ = surface.DamageBuffer(0, 0, int32(n), int32(n))
	_ = surface.Commit()
	return &fallbackCursor{surface, buffer, data, center.Div(scale)}
}
