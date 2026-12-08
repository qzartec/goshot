package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rajveermalviya/go-wayland/wayland/client"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/sys/unix"
)

const (
	pinHistoryLimit = 5
	pinThumbSize    = 51
	pinThumbZoom    = 1.5
	pinHistoryWidth = (pinThumbSize*3+1)/2 + 10
)

var pinHistoryBackground = color.RGBA{0, 0, 0, 77}

func (p *pinView) historyStripWidth() int { return min(p.dp(pinHistoryWidth), max(1, p.w-p.dp(96))) }

type pinHistoryEntry struct {
	file    *os.File
	path    string
	img     *image.RGBA
	preview *image.RGBA
}

func storePinHistory(dir string, img *image.RGBA) (entries []pinHistoryEntry, err error) {
	var opened []*os.File
	defer func() {
		if err != nil {
			for _, file := range opened {
				_ = file.Close()
			}
		}
	}()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(dir, ".lock")
	lockFD, err := unix.Open(lockPath, unix.O_CREAT|unix.O_RDWR|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	lock := os.NewFile(uintptr(lockFD), lockPath)
	defer lock.Close()
	if err = flockRetry(lockFD, unix.LOCK_EX); err != nil {
		return nil, err
	}
	defer flockRetry(lockFD, unix.LOCK_UN)
	data, err := encodePNG(img)
	if err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(dir, ".pin-*.tmp")
	if err != nil {
		return nil, err
	}
	temp := f.Name()
	defer os.Remove(temp)
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	name := filepath.Join(dir, "pin-"+time.Now().UTC().Format("20060102T150405.000000000")+"-"+filepath.Base(temp)[5:]+".png")
	if err = os.Rename(temp, name); err != nil {
		return nil, err
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, file := range files {
		if file.Type().IsRegular() && strings.HasPrefix(file.Name(), "pin-") && strings.HasSuffix(file.Name(), ".png") {
			paths = append(paths, filepath.Join(dir, file.Name()))
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(paths)))
	for i, path := range paths {
		if i >= pinHistoryLimit {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return nil, fmt.Errorf("remove old pin: %w", err)
			}
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		opened = append(opened, f)
		if path == name {
			entries = append(entries, pinHistoryEntry{path: path, img: img, file: f})
			continue
		}
		decoded, err := png.Decode(io.LimitReader(f, portalPNGMaxBytes))
		if err == nil {
			preview := image.NewRGBA(image.Rect(0, 0, 128, 128))
			fitPinImage(preview, preview.Bounds(), toRGBA(decoded))
			entries = append(entries, pinHistoryEntry{path: path, preview: preview, file: f})
		} else {
			f.Close()
		}
	}
	return entries, nil
}

var pinOrange = color.RGBA{255, 145, 30, 255}

func (p *pinView) pinRects() (image.Rectangle, []image.Rectangle) {
	gap := p.dp(5)
	strip := p.historyStripWidth()
	content := image.Rect(strip, 0, p.w, p.h)
	base := max(1, min(p.dp(pinThumbSize), (p.h-gap*6)/5))
	scales := p.historyTargets()
	if p.display != nil && !reducedMotion() && len(p.historyScales) == pinHistoryLimit {
		scales = p.historyScales
	}
	sizes := make([]int, pinHistoryLimit)
	total := 0
	for i, s := range scales {
		sizes[i] = max(1, int(math.Round(float64(base)*s)))
		total += sizes[i]
	}
	fit := min(1.0, float64(max(pinHistoryLimit, p.h-gap*6))/float64(total))
	var thumbs []image.Rectangle
	y := gap
	for _, size := range sizes {
		size = max(1, min(strip-2*gap, int(float64(size)*fit)))
		x := strip - gap - size
		thumbs = append(thumbs, image.Rect(x, y, x+size, y+size))
		y += size + gap
	}
	return content, thumbs
}

func fitPinImage(dst *image.RGBA, area image.Rectangle, src *image.RGBA, opaque ...bool) {
	if area.Empty() || src == nil || src.Bounds().Empty() {
		return
	}
	zoom := min(float64(area.Dx())/float64(src.Bounds().Dx()), float64(area.Dy())/float64(src.Bounds().Dy()))

	w, h := max(1, int(float64(src.Bounds().Dx())*zoom)), max(1, int(float64(src.Bounds().Dy())*zoom))
	at := area.Min.Add(image.Pt((area.Dx()-w)/2, (area.Dy()-h)/2))
	op := draw.Over
	if len(opaque) > 0 && opaque[0] {
		op = draw.Src
	}
	xdraw.ApproxBiLinear.Scale(dst, image.Rectangle{Min: at, Max: at.Add(image.Pt(w, h))}, src, src.Bounds(), op, nil)
}

func (p *pinView) drawPin() {
	draw.Draw(p.frame, p.frame.Bounds(), image.NewUniform(pinHistoryBackground), image.Point{}, draw.Src)
	area, thumbs := p.pinRects()
	fillRect(p.frame, area, pinOrange)
	inner := area.Inset(p.dp(2))
	fillRect(p.frame, inner, color.RGBA{28, 30, 34, 255})
	source := p.original
	if source == nil {
		source = p.img
	}
	if source != p.sourceCache {
		p.sourceCache = source
		p.sourceOpaque = source.Opaque()
	}
	fitPinImage(p.frame, inner, source, p.sourceOpaque)
	for i, r := range thumbs {
		c := color.RGBA{75, 78, 84, 255}
		if i == p.historyIndex {
			c = pinOrange
		}
		fillRect(p.frame, r, c)
		fillRect(p.frame, r.Inset(p.dp(2)), color.RGBA{0, 0, 0, 255})
		if i < len(p.history) {
			entry := &p.history[i]
			if entry.preview == nil && entry.img != nil {
				entry.preview = image.NewRGBA(image.Rect(0, 0, 128, 128))
				fitPinImage(entry.preview, entry.preview.Bounds(), entry.img)
			}
			fitPinImage(p.frame, r.Inset(p.dp(2)), entry.preview)
		}
	}
	p.drawPinControls()
}

func (p *pinView) selectHistory(i int) {
	if i < 0 || i >= len(p.history) {
		return
	}
	if p.history[i].img == nil {
		f := p.history[i].file
		var err error
		if f == nil {
			f, err = os.Open(p.history[i].path)
			if err == nil {
				p.history[i].file = f
			}
		}
		if err == nil {
			_, err = f.Seek(0, 0)
		}
		if err != nil {
			p.notice = "Failed to load history image"
			p.flush()
			return
		}
		img, err := png.Decode(io.LimitReader(f, portalPNGMaxBytes))
		if err != nil {
			p.notice = "Failed to load history image"
			p.flush()
			return
		}
		p.history[i].img = toRGBA(img)
	}
	for j := range p.history {
		if j != i && p.history[j].path != "" {
			if p.history[j].preview == nil && p.history[j].img != nil {
				p.history[j].preview = image.NewRGBA(image.Rect(0, 0, 128, 128))
				fitPinImage(p.history[j].preview, p.history[j].preview.Bounds(), p.history[j].img)
			}
			p.history[j].img = nil
		}
	}
	p.historyIndex = i
	p.original = p.history[i].img
	p.img = p.original
	p.sourceCache = nil
	p.pngBytes = nil
	p.notice = ""
	p.lastClick = time.Time{}
	p.flush()
}

func (p *pinView) historyTargets() []float64 {
	scales := make([]float64, pinHistoryLimit)
	gap := p.dp(5)
	base := max(1, min(p.dp(pinThumbSize), (p.h-gap*6)/5))
	strip := p.historyStripWidth()
	for i := range scales {
		scales[i] = 1
		if !p.historyInside || p.menuOpen || i >= len(p.history) {
			continue
		}
		d := math.Hypot(float64(p.lastX-(strip-gap-base+base/2)), float64(p.lastY-(gap+i*(base+gap)+base/2)))
		radius := float64(base) * 1.8
		if d < radius {
			t := d / radius
			scales[i] += (pinThumbZoom - 1) * (1 - t*t) * (1 - t*t)
		}
	}
	return scales
}

func (p *pinView) updateHistoryHover(point image.Point) {
	p.lastX, p.lastY = point.X, point.Y
	wasInside := p.historyInside
	strip := p.historyStripWidth()
	p.historyInside = point.In(image.Rect(0, 0, strip, p.h))
	if wasInside || p.historyInside {
		p.flush()
	}
}

func (p *pinView) advanceHistoryMotion() {
	targets := p.historyTargets()
	if len(p.historyScales) != len(targets) {
		p.historyScales = make([]float64, len(targets))
		for i := range p.historyScales {
			p.historyScales[i] = 1
		}
	}
	now := time.Now()
	elapsed := now.Sub(p.historyMotionAt).Seconds()
	if p.historyMotionAt.IsZero() {
		elapsed = 1.0 / 60
	}
	p.historyMotionAt = now
	amount := 1 - math.Exp(-min(elapsed, .05)*24)
	for i, target := range targets {
		p.historyScales[i] += (target - p.historyScales[i]) * amount
		if math.Abs(p.historyScales[i]-target) < .002 {
			p.historyScales[i] = target
		}
	}
}

func (p *pinView) scheduleHistoryMotion() {
	if p.surface == nil || p.closed || p.historyMotionPending || reducedMotion() {
		return
	}
	moving := false
	for i, target := range p.historyTargets() {
		if i >= len(p.historyScales) || math.Abs(p.historyScales[i]-target) > .002 {
			moving = true
			break
		}
	}
	if !moving {
		return
	}
	p.requestPinFrame()
}

func (p *pinView) requestPinFrame() {
	if p.surface == nil || p.closed || p.historyMotionPending {
		return
	}
	cb, err := p.surface.Frame()
	if err != nil {
		return
	}
	p.historyMotionPending = true
	cb.SetDoneHandler(func(client.CallbackDoneEvent) {
		p.historyMotionPending = false
		if !p.closed {
			p.finishPinConfigure()
			p.flush()
		}
	})
	_ = p.surface.Commit()
}

func closePinHistory(entries []pinHistoryEntry) {
	for i := range entries {
		if entries[i].file != nil {
			_ = entries[i].file.Close()
			entries[i].file = nil
		}
	}
}

func (p *pinView) releaseHistoryFrames() {
	for i := range p.history {
		entry := &p.history[i]
		if entry.img != nil && entry.file != nil {
			if entry.preview == nil {
				entry.preview = image.NewRGBA(image.Rect(0, 0, 128, 128))
				fitPinImage(entry.preview, entry.preview.Bounds(), entry.img)
			}
			entry.img = nil
		}
	}
	p.sourceCache = nil
}
