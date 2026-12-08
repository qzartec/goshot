package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rajveermalviya/go-wayland/wayland/client"
	wp "github.com/rajveermalviya/go-wayland/wayland/stable/viewporter"
	xdgshell "github.com/rajveermalviya/go-wayland/wayland/stable/xdg-shell"
	xdgoutput "github.com/rajveermalviya/go-wayland/wayland/unstable/xdg-output-v1"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/sys/unix"
)

type Tool int

const (
	ToolSelect Tool = iota
	ToolPencil
	ToolLine
	ToolArrow
	ToolRect
	ToolEllipse
	ToolMarker
	ToolText
	ToolPixelate
	ToolInvert
	ToolCircleCount
	ToolMove
)

type anno struct {
	tool        Tool
	start       image.Point
	end         image.Point
	points      []image.Point
	text        string
	font        string
	col         color.RGBA
	wide        bool
	num         int
	size        int
	thick       int
	strokeScale float64
}

type iconKind int

const (
	icoPencil iconKind = iota
	icoLine
	icoArrow
	icoRect
	icoEllipse
	icoMarker
	icoText
	icoPixelate
	icoUndo
	icoRedo
	icoCopy
	icoSave
	icoCancel
	icoSelection
	icoInvert
	icoCircleCount
	icoMove
	icoPin
	icoPlus
	icoMinus
	icoPicker
	icoRotateLeft
	icoRotateRight
	icoOpacityDec
	icoOpacityInc
	icoClose
	icoVideo
	icoOCR
	icoBarcode
	icoSettings
	icoPrev
	icoNext
)

type tbButton struct {
	rect       image.Rectangle
	kind       int
	tool       Tool
	action     int
	icon       iconKind
	col        color.RGBA
	colorIndex int
}

const (
	actTool = iota
	actUndo
	actRedo
	actCopy
	actSave
	actCancel
	actColor
	actPin
	actSizeInc
	actSizeDec
	actColorPick
	actVideo
	actToolbarPrev
	actToolbarNext
	actOCR
	actBarcode
	actSettings
)

type editAction int

const (
	ActionSave editAction = iota
	ActionCopy
	ActionExternal
)

const (
	modeNone = iota
	modeNew
	modeMove
	modeResize
)

var (
	colDim    = color.RGBA{9, 10, 12, 255}
	colWhite  = color.RGBA{0xff, 0xff, 0xff, 255}
	colBar    = color.RGBA{0x1d, 0x1e, 0x21, 0xf2}
	colBarBor = color.RGBA{0x3a, 0x3c, 0x42, 0xff}
	colBubble = color.RGBA{0x2a, 0x2c, 0x31, 0xff}
	colHover  = color.RGBA{0x3a, 0x3d, 0x44, 0xff}
	colAccent = color.RGBA{0xff, 0x45, 0x3a, 0xff}

	palette = []color.RGBA{
		{0xff, 0x45, 0x3a, 255},
		{0xff, 0x9f, 0x0a, 255},
		{0xff, 0xc4, 0x00, 255},
		{0x32, 0xd7, 0x4b, 255},
		{0x0a, 0x84, 0xff, 255},
		{0xa8, 0x55, 0xf7, 255},
		{0xff, 0xff, 0xff, 255},
	}
)

type outputInfo struct {
	name      string
	logical   image.Point
	output    *client.Output
	w, h      int
	scale     int
	x, y      int
	transform int32
}

type screenGeom struct {
	Name              string
	W, H, Scale, X, Y int
}

type plannedScreen struct {
	out  *outputInfo
	rect image.Rectangle
}

type editScreen struct {
	output     *client.Output
	surface    *client.Surface
	toplevel   *xdgshell.Toplevel
	rect       image.Rectangle
	scale      int
	shmData    []byte
	shmBuf     *client.Buffer
	released   bool
	dirty      bool
	damage     image.Rectangle
	configured bool
	logical    image.Point
	viewport   *wp.Viewport
}

type captureWarningKey struct{}

type wlEditor struct {
	recordingLimitSeconds       *int
	recordingHidden             bool
	idleGeneration              uint64
	settingsLanguageIndex       int
	captureWarning              string
	keyboardWarning             string
	copyCapture                 func([]byte) error
	pinLauncher                 func([]byte) error
	idle                        idleClock
	idleWarning                 string
	display                     *client.Display
	compositor                  *client.Compositor
	shm                         *client.Shm
	wmBase                      *xdgshell.WmBase
	viewporter                  *wp.Viewporter
	windowLogical               image.Point
	windowContentLogical        image.Point
	canvas                      image.Rectangle
	uiScale                     float64
	original                    image.Image
	seat                        *client.Seat
	outputs                     []*outputInfo
	screens                     []*editScreen
	plan                        []plannedScreen
	only                        *screenGeom
	onlyIdx                     *int
	windowSize                  image.Point
	windowFullscreen            bool
	active                      *editScreen
	pointer                     *client.Pointer
	cursorManager, cursorDevice *cursorProxy
	cursorSerial, cursorCurrent uint32
	cursorFallback              map[[2]int]*fallbackCursor
	keyboard                    *client.Keyboard

	w, h, scale int

	bright                   *image.RGBA
	dim                      *image.RGBA
	pix                      *image.RGBA
	frame                    *image.RGBA
	frameChanged             bool
	previousFrame, xrgbFrame []byte

	sel     image.Rectangle
	mode    int
	handle  int
	start   image.Point
	origSel image.Rectangle

	tool       Tool
	col        color.RGBA
	customCol  color.RGBA
	hasCustom  bool
	font       string
	thick      int
	numberSize int
	circles    int
	annos      []anno
	current    *anno
	history    []editorSnapshot
	redo       []editorSnapshot

	textAnno      *anno
	textEditing   bool
	sizeEdit      int
	sizeInput     string
	textEditIndex int
	textBackup    anno
	textCaret     int
	textSize      int
	shift         bool
	ctrl          bool
	caps          bool
	keyGroup      uint32
	keyGroups     [4]map[uint32]keyDef

	buttons                 []tbButton
	barDirty                bool
	toolbarPage             int
	hover                   int
	motionScales            []float64
	motionAt                time.Time
	motionPending           bool
	needsRedraw             bool
	fullRedraw              bool
	lastUIBounds            image.Rectangle
	lastSelection           image.Rectangle
	pendingRegion           image.Rectangle
	presented               bool
	timers                  map[*time.Timer]struct{}
	wakes                   map[uint32]*delayedWake
	closed                  chan struct{}
	repeatRate, repeatDelay int32
	repeatKey               uint32
	repeatGeneration        uint64
	xkb                     *nativeKeyboard
	modal                   bool
	pickingColor            bool
	colorPalette            *colorPaletteState
	swatches                [7]color.RGBA

	toolMenuScroll   int
	toolMenu         bool
	toolMenuTool     Tool
	toolMenuAnchor   image.Rectangle
	toolMenuHover    int
	toolMenuHoverIdx int
	toolMenuDrag     int
	fontOpen         bool
	fontScroll       int

	lastX, lastY             int
	sizeHintUntil            time.Time
	sizeHintPos              image.Point
	persist                  bool
	barcodeRecognized        bool
	barcodeText, barcodeType string
	barcodeBusy, barcodeOpen bool
	ocrCfg                   *ocrConfig
	ocrWorker                *ocrWorker
	ocrModels                *ocrModelManager
	ocrStatus                ocrStatus
	ocrText                  string
	ocrKey                   ocrResultKey
	ocrResultOK              bool
	ocrGen                   uint64
	ocrImageRev              uint64
	ocrJobGen                uint64
	ocrAvail                 bool
	ocrAvailWhy              string
	ocrErrText               string
	ocrPreview               *ocrTextPreview
	ocrNotice                string
	ocrNoticeTill            time.Time
	ocrNoticeScheduled       bool
	ocrCopyDone              chan ocrCopyResult
	ocrCopySeq               uint64
	ocrCopyUntil             time.Time
	ocrCopyPollScheduled     bool
	ocrPollUntil             time.Time
	ocrPollScheduled         bool

	settingsOpen          bool
	settingsPollScheduled bool
	settingsDraft         editorSettings
	settingsModels        map[string]ocrModelState
	settingsSearch        string
	settingsFocus         int
	settingsHover         int
	settingsLangOpen      bool
	settingsLangScroll    int
	settingsUnit          float64
	settingsConfirm       int
	settingsConfirmCode   string
	settingsPendingApply  bool
	settingsError         string
	settingsNotice        string

	done   bool
	result []byte
	action editAction
	err    error
}

func bindGlobal(ctx *client.Context, reg *client.Registry, name uint32, iface string, version uint32, obj client.Proxy) error {
	ifaceLen := len(iface) + 1
	padded := (ifaceLen + 3) &^ 3
	reqLen := 8 + 4 + 4 + padded + 4 + 4
	buf := make([]byte, reqLen)
	client.PutUint32(buf[0:], reg.ID())
	client.PutUint32(buf[4:], uint32(reqLen<<16))
	client.PutUint32(buf[8:], name)
	client.PutUint32(buf[12:], uint32(ifaceLen))
	copy(buf[16:], iface)
	off := 16 + padded
	client.PutUint32(buf[off:], version)
	client.PutUint32(buf[off+4:], obj.ID())
	return ctx.WriteMsg(buf, nil)
}

func sendString(ctx *client.Context, id uint32, opcode uint16, s string) error {
	n := len(s) + 1
	padded := (n + 3) &^ 3
	reqLen := 8 + 4 + padded
	buf := make([]byte, reqLen)
	client.PutUint32(buf[0:], id)
	client.PutUint32(buf[4:], uint32(reqLen<<16)|uint32(opcode))
	client.PutUint32(buf[8:], uint32(n))
	copy(buf[12:], s)
	return ctx.WriteMsg(buf, nil)
}

func editImage(ctx context.Context, img image.Image) ([]byte, editAction, error) {
	return editImageOn(ctx, img, nil, nil)
}

func editImageOnMonitor(ctx context.Context, img image.Image, geom screenGeom) ([]byte, editAction, error) {
	return editImageOn(ctx, img, &geom, nil)
}

func editImageOnOutput(ctx context.Context, img image.Image, index int) ([]byte, editAction, error) {
	return editImageOn(ctx, img, nil, &index)
}

func editCapturedWindow(ctx context.Context, img image.Image, logical ...image.Point) ([]byte, editAction, error) {
	return editImageMode(ctx, img, nil, nil, true, logical...)
}

func editImageOn(ctx context.Context, img image.Image, only *screenGeom, onlyIdx *int) ([]byte, editAction, error) {
	return editImageMode(ctx, img, only, onlyIdx, false)
}

func editImageMode(ctx context.Context, img image.Image, only *screenGeom, onlyIdx *int, window bool, logical ...image.Point) ([]byte, editAction, error) {
	setCaptureMode(ctx, "editor")
	st := loadEditorSettings()
	e := &wlEditor{
		scale: 1, col: palette[0], thick: 3, hover: -1,
		only: only, onlyIdx: onlyIdx, textEditIndex: -1, persist: true,
	}
	if window {
		e.windowSize = img.Bounds().Size()
		if len(logical) > 0 {
			e.windowContentLogical = logical[0]
		}
	}
	copyExport := &editorCopyExport{}
	e.copyCapture = func(data []byte) error { return copyExport.copy(ctx, data) }
	applyEditorSettings(e, st)
	if err := e.initWithContext(ctx, img); err != nil {
		e.close()
		return nil, 0, err
	}
	e.initOCR()
	e.applyCaptureWarning(ctx)
	defer e.close()
	for {
		data, action, err := e.run(ctx)
		if !errors.Is(err, errRecordVideo) {
			return data, action, err
		}
		err = e.recordFromEditor(ctx, recordVideo)
		if lease, ok := ctx.Value(captureSessionKey{}).(*captureSession); ok && lease.released.Load() && err != nil {
			return nil, 0, err
		}
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		if err == nil {
			return []byte{}, ActionExternal, nil
		}
	}
}

func applyEditorSettings(e *wlEditor, st editorSettings) {
	e.recordingLimitSeconds = st.RecordingLimitSeconds
	for i, value := range st.Palette {
		if c, ok := parseColor(value); ok {
			e.swatches[i] = c
		}
	}
	if c, ok := parseColor(st.Color); ok {
		e.col = c
	}
	e.thick = clampInt(st.Thick, 2, 12)
	e.textSize = clampInt(st.TextSize, 10, 64)
	e.numberSize = clampInt(st.NumberSize, 10, 96)
	e.ocrCfg = normalizeOCRConfig(st.OCR)
	if st.HasCustom {
		if c, ok := parseColor(st.CustomColor); ok {
			e.customCol = c
			e.hasCustom = true
		}
	}
	if st.Font != "" {
		found := false
		for _, f := range uiFonts() {
			if f.name == st.Font {
				found = true
				break
			}
		}
		if found {
			e.font = st.Font
		}
	}
}

func (e *wlEditor) init(img image.Image) error {
	return e.initWithContext(context.Background(), img)
}

func (e *wlEditor) initWithContext(ctx context.Context, img image.Image) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	d, err := client.Connect("")
	if err != nil {
		return fmt.Errorf("Wayland is not available: %w", err)
	}
	e.display = d
	e.closed = make(chan struct{})
	stopWatching := e.watchContext(ctx)
	defer stopWatching()
	d.SetDeleteIdHandler(e.deletedID)
	wlCtx := d.Context()
	var outputManager *xdgoutput.OutputManager
	d.SetErrorHandler(func(ev client.DisplayErrorEvent) {
		fmt.Fprintf(os.Stderr, "goshot: wayland protocol error: code=%d: %s\n", ev.Code, ev.Message)
	})

	reg, err := d.GetRegistry()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	reg.SetGlobalHandler(func(ev client.RegistryGlobalEvent) {
		switch ev.Interface {
		case "wp_cursor_shape_manager_v1":
			e.cursorManager = &cursorProxy{}
			wlCtx.Register(e.cursorManager)
			_ = bindGlobal(wlCtx, reg, ev.Name, ev.Interface, 1, e.cursorManager)
		case "wl_compositor":
			if e.compositor == nil {
				e.compositor = client.NewCompositor(wlCtx)
				_ = bindGlobal(wlCtx, reg, ev.Name, ev.Interface, min32(ev.Version, 4), e.compositor)
			}
		case "wp_viewporter":
			if e.viewporter == nil {
				e.viewporter = wp.NewViewporter(wlCtx)
				_ = bindGlobal(wlCtx, reg, ev.Name, ev.Interface, 1, e.viewporter)
			}
		case "wl_shm":
			if e.shm == nil {
				e.shm = client.NewShm(wlCtx)
				_ = bindGlobal(wlCtx, reg, ev.Name, ev.Interface, 1, e.shm)
			}
		case "wl_seat":
			if e.seat == nil {
				e.seat = client.NewSeat(wlCtx)
				_ = bindGlobal(wlCtx, reg, ev.Name, ev.Interface, min32(ev.Version, 5), e.seat)
				e.seat.SetCapabilitiesHandler(func(ev client.SeatCapabilitiesEvent) {
					if ev.Capabilities&1 != 0 && e.pointer == nil {
						if p, err := e.seat.GetPointer(); err == nil {
							e.pointer = p
							e.setupPointer(p)
						}
					}
					if ev.Capabilities&2 != 0 && e.keyboard == nil {
						if kb, err := e.seat.GetKeyboard(); err == nil {
							e.keyboard = kb
							e.setupKeyboard(kb)
						}
					}
				})
			}
		case "xdg_wm_base":
			if e.wmBase == nil {
				e.wmBase = xdgshell.NewWmBase(wlCtx)
				_ = bindGlobal(wlCtx, reg, ev.Name, ev.Interface, min32(ev.Version, 2), e.wmBase)
			}
		case "zxdg_output_manager_v1":
			outputManager = xdgoutput.NewOutputManager(wlCtx)
			_ = bindGlobal(wlCtx, reg, ev.Name, ev.Interface, min32(ev.Version, 3), outputManager)
		case "wl_output":
			oi := &outputInfo{output: client.NewOutput(wlCtx), scale: 1}
			_ = bindGlobal(wlCtx, reg, ev.Name, ev.Interface, min32(ev.Version, 4), oi.output)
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
			e.outputs = append(e.outputs, oi)
		}
	})
	if err := e.roundtrip(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}

	if e.compositor == nil || e.shm == nil || e.wmBase == nil {
		return fmt.Errorf("compositor does not provide wl_compositor/wl_shm/xdg_wm_base")
	}
	e.wmBase.SetPingHandler(func(ev xdgshell.WmBasePingEvent) {
		_ = e.wmBase.Pong(ev.Serial)
	})
	configureOutputGeometry(outputManager, e.outputs)
	if err := e.roundtrip(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}

	if err := e.planScreens(); err != nil {
		return err
	}
	if err := e.prepareImages(img); err != nil {
		return err
	}
	return e.createScreens(ctx)
}

func (e *wlEditor) roundtrip() error {
	cb, err := e.display.Sync()
	if err != nil {
		return err
	}
	done := false
	cb.SetDoneHandler(func(client.CallbackDoneEvent) { done = true })
	for !done {
		if err := e.display.Context().Dispatch(); err != nil {
			return err
		}
	}
	return nil
}

func layoutOutputs(gs []screenGeom) (w, h, scale int, rects []image.Rectangle) {
	valid := make([]screenGeom, 0, len(gs))
	for _, g := range gs {
		if g.W <= 0 || g.H <= 0 {
			continue
		}
		if g.Scale < 1 {
			g.Scale = 1
		}
		valid = append(valid, g)
	}
	if len(valid) == 0 {
		return 1920, 1080, 1, []image.Rectangle{image.Rect(0, 0, 1920, 1080)}
	}
	scale = valid[0].Scale
	for _, g := range valid[1:] {
		if g.Scale != scale {
			valid = valid[:1]
			break
		}
	}
	minX, minY := valid[0].X, valid[0].Y
	for _, g := range valid[1:] {
		if g.X < minX {
			minX = g.X
		}
		if g.Y < minY {
			minY = g.Y
		}
	}
	rects = make([]image.Rectangle, len(valid))
	for i, g := range valid {
		x := (g.X - minX) * scale
		y := (g.Y - minY) * scale
		r := image.Rect(x, y, x+g.W, y+g.H)
		rects[i] = r
		if r.Max.X > w {
			w = r.Max.X
		}
		if r.Max.Y > h {
			h = r.Max.Y
		}
	}
	return w, h, scale, rects
}

func (e *wlEditor) planScreens() error {
	valid := make([]*outputInfo, 0, len(e.outputs))
	for _, oi := range e.outputs {
		if oi.w > 0 && oi.h > 0 {
			if oi.scale < 1 {
				oi.scale = 1
			}
			valid = append(valid, oi)
		}
	}
	sort.SliceStable(valid, func(i, j int) bool {
		if valid[i].x != valid[j].x {
			return valid[i].x < valid[j].x
		}
		return valid[i].y < valid[j].y
	})

	if e.windowSize.X > 0 && e.windowSize.Y > 0 {
		var selected *outputInfo
		if len(valid) > 0 {
			selected = valid[0]
		}
		desktop := image.Pt(1280, 800)
		deviceScale := 1.0
		if selected != nil {
			deviceScale = float64(selected.scale)
			desktop = image.Pt(selected.w/selected.scale, selected.h/selected.scale)
		}
		if ms, err := listMonitors(); err == nil && e.display != nil {
			for _, m := range ms {
				if m.Primary {
					desktop = image.Pt(int(m.LogicalW()), int(m.LogicalH()))
					deviceScale = m.Scale
					for _, oi := range valid {
						if oi.x == int(m.X) && oi.y == int(m.Y) {
							selected = oi
							break
						}
					}
					break
				}
			}
		}
		p := planImagePresentation(e.windowSize, desktop, deviceScale, true, e.windowContentLogical)
		e.w, e.h = p.buffer.X, p.buffer.Y
		e.scale = int(p.scale)
		e.uiScale = p.scale
		e.windowLogical = p.logical
		e.canvas = p.canvas
		e.sel = p.canvas
		e.windowFullscreen = false
		e.plan = []plannedScreen{{out: selected, rect: image.Rect(0, 0, e.w, e.h)}}
		return nil
	}

	if e.onlyIdx != nil {
		idx := *e.onlyIdx
		if idx < 0 || idx >= len(valid) {
			return fmt.Errorf("selected monitor is no longer available")
		}
		oi := valid[idx]
		e.w, e.h, e.scale = oi.w, oi.h, oi.scale
		e.selectedOutputScale(oi)
		e.plan = []plannedScreen{{out: oi, rect: image.Rect(0, 0, oi.w, oi.h)}}
		return nil
	}

	if e.only != nil {
		match := matchOutput(valid, *e.only)
		if match == nil {
			return fmt.Errorf("selected monitor is no longer available")
		}
		e.w, e.h, e.scale = match.w, match.h, match.scale
		e.selectedOutputScale(match)
		e.plan = []plannedScreen{{out: match, rect: image.Rect(0, 0, match.w, match.h)}}
		return nil
	}

	for _, oi := range valid {
		if oi.logical.X > 0 && math.Abs(oi.monitor().Scale-float64(oi.scale)) > .001 {
			selected := valid[0]
			e.captureWarning = fmt.Sprintf("Showing %s only; other monitors are not included", selected.name)
			e.w, e.h, e.scale = selected.w, selected.h, selected.scale
			e.selectedOutputScale(selected)
			e.plan = []plannedScreen{{out: selected, rect: image.Rect(0, 0, e.w, e.h)}}
			return nil
		}
	}
	gs := make([]screenGeom, len(valid))
	for i, oi := range valid {
		gs[i] = screenGeom{W: oi.w, H: oi.h, Scale: oi.scale, X: oi.x, Y: oi.y}
	}
	var rects []image.Rectangle
	e.w, e.h, e.scale, rects = layoutOutputs(gs)
	if len(rects) < len(valid) {
		e.captureWarning = fmt.Sprintf("Showing %s only; other monitors are not included", valid[0].name)
		valid = valid[:len(rects)]
	}
	e.plan = e.plan[:0]
	for i, r := range rects {
		ps := plannedScreen{rect: r}
		if i < len(valid) {
			ps.out = valid[i]
		}
		e.plan = append(e.plan, ps)
	}
	return nil
}

func matchOutput(valid []*outputInfo, want screenGeom) *outputInfo {
	if want.Name != "" {
		named := false
		for _, oi := range valid {
			if oi.name != "" {
				named = true
			}
			if oi.name == want.Name {
				return oi
			}
		}
		if named {
			return nil
		}
	}
	for _, oi := range valid {
		if oi.x == want.X && oi.y == want.Y &&
			oi.w == want.W && oi.h == want.H && oi.scale == want.Scale {
			return oi
		}
	}
	var bySize *outputInfo
	for _, oi := range valid {
		if oi.w == want.W && oi.h == want.H && oi.scale == want.Scale {
			if bySize != nil {
				return nil
			}
			bySize = oi
		}
	}
	return bySize
}

func (e *wlEditor) prepareImages(src image.Image) error {
	if e.w <= 0 || e.h <= 0 {
		return fmt.Errorf("failed to determine the screen size")
	}
	if !e.canvas.Empty() {
		e.bright = image.NewRGBA(image.Rect(0, 0, e.w, e.h))
		fillRect(e.bright, e.bright.Bounds(), colDim)
		e.original = src
		preview := fitRGBA(toRGBA(src), e.canvas.Dx(), e.canvas.Dy())
		draw.Draw(e.bright, e.canvas, preview, image.Point{}, draw.Src)
	} else if b := src.Bounds(); b.Dx() == e.w && b.Dy() == e.h {
		e.bright = image.NewRGBA(image.Rect(0, 0, e.w, e.h))
		draw.Draw(e.bright, e.bright.Bounds(), src, b.Min, draw.Src)
	} else {
		if e.only == nil && e.onlyIdx == nil && len(e.plan) == 1 && len(outputMonitors(e.outputs)) > 1 {
			monitors := outputMonitors(e.outputs)
			selected := e.plan[0].out
			src = cropToMonitor(src, selected.monitor(), layoutOf(monitors))
		}
		e.bright = cropOrScale(src, e.w, e.h)
	}
	e.dim = cloneRGBA(e.bright)
	for i := 0; i < len(e.dim.Pix); i += 4 {
		e.dim.Pix[i] = uint8(uint32(e.dim.Pix[i]) * 28 / 100)
		e.dim.Pix[i+1] = uint8(uint32(e.dim.Pix[i+1]) * 29 / 100)
		e.dim.Pix[i+2] = uint8(uint32(e.dim.Pix[i+2]) * 32 / 100)
	}
	e.pix = nil
	e.frame = image.NewRGBA(image.Rect(0, 0, e.w, e.h))
	return nil
}

func (e *wlEditor) createScreens(ctx context.Context) error {
	for _, ps := range e.plan {
		s := &editScreen{rect: ps.rect, scale: e.scale}
		if ps.out != nil {
			s.output = ps.out.output
			s.logical = ps.out.logicalSize()
		}
		if err := e.createScreen(s); err != nil {
			if s.shmData != nil {
				_ = unix.Munmap(s.shmData)
				s.shmData = nil
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		e.screens = append(e.screens, s)
	}
	for {
		all := true
		for _, s := range e.screens {
			if !s.configured {
				all = false
				break
			}
		}
		if all {
			break
		}
		if e.done {
			if e.err != nil {
				return e.err
			}
			return ErrCancelled
		}
		if err := e.display.Context().Dispatch(); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
	}
	e.compose(true)
	e.flush()
	return nil
}

func (e *wlEditor) createScreen(s *editScreen) error {
	surf, err := e.compositor.CreateSurface()
	if err != nil {
		return err
	}
	s.surface = surf
	if e.viewporter != nil {
		s.viewport, err = e.viewporter.GetViewport(surf)
		if err != nil {
			return err
		}
	} else if e.scale > 1 {
		_ = surf.SetBufferScale(int32(e.scale))
	}
	if s.logical.X <= 0 {
		s.logical = image.Pt(s.rect.Dx()/max(1, e.scale), s.rect.Dy()/max(1, e.scale))
	}
	if e.windowLogical.X > 0 {
		s.logical = e.windowLogical
	}
	if s.viewport != nil {
		_ = s.viewport.SetDestination(int32(s.logical.X), int32(s.logical.Y))
	}
	xs, err := e.wmBase.GetXdgSurface(surf)
	if err != nil {
		return err
	}
	top, err := xs.GetToplevel()
	if err != nil {
		return err
	}
	s.toplevel = top
	pending := s.logical
	top.SetConfigureHandler(func(ev xdgshell.ToplevelConfigureEvent) {
		if ev.Width > 0 && ev.Height > 0 {
			pending = image.Pt(int(ev.Width), int(ev.Height))
			if e.windowSize.X > 0 {
				pending = fitLogicalSize(s.rect.Size(), pending)
			}
		}
	})
	xs.SetConfigureHandler(func(ev xdgshell.SurfaceConfigureEvent) {
		_ = xs.AckConfigure(ev.Serial)
		if s.viewport != nil && pending.X > 0 && pending.Y > 0 {
			s.logical = pending
			_ = s.viewport.SetDestination(int32(pending.X), int32(pending.Y))
			if len(e.screens) == 1 {
				e.uiScale = float64(s.rect.Dx()) / float64(pending.X)
			}
		}
		s.configured = true
		if e.frame != nil {
			e.compose(true)
			e.flush()
		}
	})
	top.SetCloseHandler(func(xdgshell.ToplevelCloseEvent) {
		e.err = ErrCancelled
		e.done = true
	})
	if err := e.createScreenBuffer(s); err != nil {
		return err
	}
	if err := e.restoreScreenState(s); err != nil {
		return err
	}
	_ = surf.Commit()
	return nil
}

func (e *wlEditor) createScreenBuffer(s *editScreen) error {
	r := s.rect
	if r.Empty() {
		return fmt.Errorf("empty monitor area")
	}
	stride := r.Dx() * 4
	size := stride * r.Dy()
	fd, err := unix.MemfdCreate("goshot", unix.MFD_CLOEXEC)
	if err != nil {
		return fmt.Errorf("memfd: %w", err)
	}
	defer unix.Close(fd)
	if err := unix.Ftruncate(fd, int64(size)); err != nil {
		return fmt.Errorf("ftruncate: %w", err)
	}
	data, err := unix.Mmap(fd, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return fmt.Errorf("mmap: %w", err)
	}
	pool, err := e.shm.CreatePool(fd, int32(size))
	if err != nil {
		_ = unix.Munmap(data)
		return fmt.Errorf("wl_shm.create_pool: %w", err)
	}
	defer pool.Destroy()
	buf, err := pool.CreateBuffer(0, int32(r.Dx()), int32(r.Dy()), int32(stride), 1)
	if err != nil {
		_ = unix.Munmap(data)
		return fmt.Errorf("wl_shm_pool.create_buffer: %w", err)
	}
	s.shmData = data
	s.shmBuf = buf
	s.released = true
	buf.SetReleaseHandler(func(client.BufferReleaseEvent) {
		s.released = true
		if s.dirty && !e.done {
			e.flush()
		}
	})
	return nil
}

func (e *wlEditor) screenAt(surf *client.Surface) *editScreen {
	for _, s := range e.screens {
		if s.surface == surf {
			return s
		}
	}
	return nil
}

func (e *wlEditor) setupPointer(p *client.Pointer) {
	p.SetEnterHandler(func(ev client.PointerEnterEvent) {
		s := e.screenAt(ev.Surface)
		if s == nil {
			return
		}
		e.active = s
		e.cursorSerial = ev.Serial
		e.cursorCurrent = 0
		point := s.bufferPoint(ev.SurfaceX, ev.SurfaceY)
		e.lastX, e.lastY = point.X, point.Y
		e.updateCursor()
	})
	p.SetLeaveHandler(func(client.PointerLeaveEvent) {
		e.cursorSerial = 0
		changed := false
		if e.hover != -1 {
			e.hover = -1
			changed = true
		}
		if e.toolMenu && (e.toolMenuHover != 0 || e.toolMenuHoverIdx != -1) {
			e.toolMenuHover, e.toolMenuHoverIdx = 0, -1
			changed = true
		}
		if changed {
			e.barDirty = true
			e.compose(true)
			e.flush()
		}
	})
	p.SetMotionHandler(func(ev client.PointerMotionEvent) {
		s := e.active
		if s == nil {
			return
		}
		point := s.bufferPoint(ev.SurfaceX, ev.SurfaceY)
		e.onMotion(point.X, point.Y)
	})
	p.SetButtonHandler(func(ev client.PointerButtonEvent) {
		x, y := e.lastX, e.lastY
		switch ev.Button {
		case 0x110:
			if ev.State == 1 {
				e.onPress(x, y, 1)
			} else {
				e.onRelease(x, y, 1)
			}
		case 0x111:
			if ev.State == 1 {
				e.onPress(x, y, 3)
			}
		}
	})
	p.SetAxisHandler(func(ev client.PointerAxisEvent) {
		e.idleInput(time.Now())
		if e.ocrPreview != nil {
			if ev.Axis == 0 {
				e.ocrPreviewScroll(int(ev.Value * e.drawScale() * 3))
			}
			return
		}
		if e.settingsOpen {
			if e.settingsLangOpen && ev.Axis == 0 {
				e.settingsLangScroll += int(ev.Value * e.drawScale() * 3)
				e.settingsLayout()
				e.compose(true)
				e.flush()
			}
			return
		}
		if e.colorPalette != nil {
			return
		}
		if e.toolMenu && !e.fontOpen && ev.Axis == 0 {
			e.toolMenuScroll += int(ev.Value * e.drawScale() * 3)
			e.compose(true)
			e.flush()
			return
		}
		if e.toolMenu && e.fontOpen && ev.Axis == 0 {
			if ev.Value > 0 {
				e.scrollFonts(3)
			} else if ev.Value < 0 {
				e.scrollFonts(-3)
			}
		}
	})
}

func (e *wlEditor) setupKeyboard(kb *client.Keyboard) {
	kb.SetKeymapHandler(e.readKeymap)
	kb.SetModifiersHandler(func(ev client.KeyboardModifiersEvent) {
		mods := ev.ModsDepressed | ev.ModsLatched
		e.shift = mods&1 != 0
		e.ctrl = mods&4 != 0
		e.caps = ev.ModsLocked&2 != 0
		e.keyGroup = ev.Group
		if e.xkb != nil {
			e.xkb.update(ev.ModsDepressed, ev.ModsLatched, ev.ModsLocked, ev.Group)
		}
	})
	kb.SetRepeatInfoHandler(func(ev client.KeyboardRepeatInfoEvent) {
		e.repeatRate, e.repeatDelay = ev.Rate, ev.Delay
		e.repeatGeneration++
	})
	kb.SetLeaveHandler(func(client.KeyboardLeaveEvent) { e.repeatGeneration++ })
	kb.SetKeyHandler(func(ev client.KeyboardKeyEvent) {
		if ev.State != 1 {
			if ev.Key == e.repeatKey {
				e.repeatGeneration++
			}
			return
		}
		e.repeatGeneration++
		e.onKey(ev.Key)
		if (e.textEditing || e.colorPalette != nil) && !e.ctrl && e.repeatRate > 0 && codeRepeats(ev.Key) && (e.xkb == nil || e.xkb.repeats(ev.Key)) {
			e.repeatKey = ev.Key
			e.repeatAfter(e.repeatGeneration, time.Duration(max(0, e.repeatDelay))*time.Millisecond)
		}
	})
}

func (e *wlEditor) run(ctx context.Context) ([]byte, editAction, error) {
	e.idle.reset(time.Now())
	e.idleGeneration++
	e.scheduleIdle()
	stopWatching := e.watchContext(ctx)
	defer stopWatching()

	for !e.done {
		if err := e.display.Context().Dispatch(); err != nil {
			if ctx.Err() != nil {
				return nil, 0, ctx.Err()
			}
			return nil, 0, err
		}
	}
	if ctx.Err() != nil {
		return nil, 0, ctx.Err()
	}
	if e.err != nil {
		return nil, 0, e.err
	}
	if e.result == nil {
		return nil, 0, ErrCancelled
	}
	return e.result, e.action, nil
}

func (e *wlEditor) close() {
	if e.closed != nil {
		close(e.closed)
		e.closed = nil
	}
	for _, c := range e.cursorFallback {
		_ = c.surface.Destroy()
		_ = c.buffer.Destroy()
		_ = unix.Munmap(c.data)
	}
	for timer := range e.timers {
		timer.Stop()
	}
	if e.xkb != nil {
		e.xkb.close()
	}
	e.closeOCR()
	e.persistSettings(true)
	for _, s := range e.screens {
		if s.shmData != nil {
			_ = unix.Munmap(s.shmData)
			s.shmData = nil
		}
	}
	if e.display != nil {
		_ = e.display.Context().Close()
	}
}

func (e *wlEditor) onPress(x, y, button int) {
	e.idleInput(time.Now())
	defer e.updateCursor()
	if e.ocrPreviewPress(x, y, button) {
		return
	}
	if e.settingsOpen {
		e.settingsPress(image.Pt(x, y), button)
		return
	}
	if e.colorPalette != nil {
		e.palettePress(image.Pt(x, y), button)
		return
	}
	if e.pickingColor {
		e.lastX, e.lastY = x, y
		if button == 1 {
			e.acceptPickedColor(image.Pt(x, y))
		} else if button == 3 {
			e.cancelColorPicker()
		}
		return
	}
	if e.modal {
		return
	}
	p := image.Pt(x, y)
	e.lastX, e.lastY = x, y
	if button == 1 {
		if axis := e.selectionSizeHit(p); axis != 0 {
			e.sizeEdit, e.sizeInput = axis, ""
			e.compose(true)
			e.flush()
			return
		}
		if e.sizeEdit != 0 {
			e.applySelectionSize()
			e.sizeEdit = 0
		}
	}
	if button == 3 && e.sel.Empty() {
		e.err = errChooseWindow
		e.done = true
		return
	}
	if button == 3 {
		if e.fontOpen {
			e.fontOpen = false
			e.compose(true)
			e.flush()
			return
		}
		wasEditing := e.textEditing
		if e.toolMenu {
			if kind, idx := e.toolMenuHit(p); kind == 1 {
				e.openColorPalette(idx)
				return
			}
		}
		if b, ok := e.buttonAt(p); ok {
			if b.action == actOCR {
				e.openOCRSettings()
				return
			}
			if b.action == actColor {
				e.openColorPalette(b.colorIndex)
			} else if b.kind == 0 && toolHasMenu(b.tool) {
				e.openToolMenu(b.tool, b.rect)
			} else if e.toolMenu {
				e.closeToolMenu()
				e.compose(true)
				e.flush()
			}
			return
		}
		if e.toolMenu {
			e.closeToolMenu()
			e.compose(true)
			e.flush()
			return
		}
		if wasEditing {
			e.commitText()
			e.compose(true)
			e.flush()
			return
		}
		if !e.sel.Empty() {
			e.remember()
			e.sel = image.Rectangle{}
			e.annos = nil
			e.textAnno = nil
			e.sizeEdit = 0
			e.redo = nil
			e.compose(true)
			e.flush()
			e.ocrSchedule()
			return
		}
		e.err = ErrCancelled
		e.done = true
		return
	}
	if button != 1 {
		return
	}
	if e.textEditing && e.textAnno != nil && e.tool == ToolText && p.In(e.textBounds(e.textAnno)) && !e.toolMenu {
		e.textCaret = e.textCaretAtX(p.X, e.textAnno)
		e.compose(true)
		e.flush()
		return
	}

	if e.toolMenu {
		if e.fontOpen {
			if i := e.fontRowAt(p); i >= 0 {
				e.applyFontIndex(i)
				return
			}
			if r, _, _ := e.fontDropdown(); p.In(r) {
				return
			}
			e.fontOpen = false
			e.compose(true)
			e.flush()
			return
		}
		kind, idx := e.toolMenuHit(p)
		if kind != 0 {
			if kind == 12 {
				e.openFontDropdown()
			} else if kind == 2 || kind == 5 {
				e.toolMenuDrag = kind
				e.toolMenuApplyAt(kind, p.X)
			} else {
				e.toolMenuApply(kind, idx)
			}
			return
		}
		if p.In(e.toolMenuLayout().panel) {
			return
		}
		e.closeToolMenu()
		if _, ok := e.buttonAt(p); !ok {
			e.compose(true)
			e.flush()
			return
		}
	}

	if len(e.buttons) > 0 {
		rects, _ := e.toolbarVisuals()
		for i, b := range e.buttons {
			if !p.In(rects[i]) && !p.In(b.rect) {
				continue
			}
			switch b.action {
			case actToolbarPrev:
				e.toolbarPage--
				e.hover = -1
			case actToolbarNext:
				e.toolbarPage++
				e.hover = -1
			case actTool:
				e.commitText()
				e.tool = b.tool
			case actUndo:
				e.undo()
			case actRedo:
				e.redoLast()
			case actCopy:
				e.export(ActionCopy)
				return
			case actBarcode:
				e.recognizeBarcode()
			case actOCR:
				if enabled, _ := e.ocrButtonState(); enabled {
					e.copyOCRResult()
				}
				e.compose(true)
				e.flush()
				return
			case actVideo:
				if e.w > 0 && e.h > 0 {
					recordCrop = e.recordingFractions()
					recordTarget = nil
					if len(e.plan) == 1 && e.plan[0].out != nil && e.windowSize.X == 0 {
						m := e.plan[0].out.monitor()
						recordTarget = &m
					}
				}
				e.err = errRecordVideo
				e.done = true
				return
			case actSave:
				e.saveAs()
				return
			case actCancel:
				e.err = ErrCancelled
				e.done = true
				return
			case actColor:
				e.col = b.col
				if e.textEditing && e.textAnno != nil {
					e.textAnno.col = e.col
				}
				e.barDirty = true
				e.persistSettings(true)
			case actColorPick:
				e.pickCustomColor()
				if e.textEditing && e.textAnno != nil {
					e.textAnno.col = e.col
				}
				e.persistSettings(true)
			case actPin:
				e.openPin()
				return
			case actSizeInc:
				if e.tool == ToolText {
					e.textSize = e.textSizeOrDefault() + 2
					if e.textSize > 64 {
						e.textSize = 64
					}
					if e.textEditing && e.textAnno != nil {
						e.textAnno.size = e.textSize
					}
				} else {
					e.thick++
					if e.thick > 12 {
						e.thick = 12
					}
				}
				e.showSizeHint()
				e.persistSettings(true)
			case actSizeDec:
				if e.tool == ToolText {
					e.textSize = e.textSizeOrDefault() - 2
					if e.textSize < 10 {
						e.textSize = 10
					}
					if e.textEditing && e.textAnno != nil {
						e.textAnno.size = e.textSize
					}
				} else {
					e.thick--
					if e.thick < 2 {
						e.thick = 2
					}
				}
				e.showSizeHint()
				e.persistSettings(true)

			}
			e.compose(true)
			e.flush()
			return
		}
	}

	if _, ok := e.buttonAt(p); ok {
		return
	}
	if e.textEditing {
		e.commitText()
	}

	if !e.canvas.Empty() && !p.In(e.canvas) && e.hitHandle(p) < 0 {
		return
	}
	if e.sel.Empty() {
		e.mode = modeNew
		e.start = p
		e.sel = image.Rect(p.X, p.Y, p.X, p.Y)
		e.compose(true)
		e.flush()
		return
	}
	if h := e.hitHandle(p); h >= 0 {
		e.mode = modeResize
		e.handle = h
		e.origSel = e.sel
		e.ocrInvalidate()
		e.start = p
		return
	}
	if p.In(e.sel) {
		if e.tool == ToolSelect || e.tool == ToolMove {
			e.mode = modeMove
			e.origSel = e.sel
			e.ocrInvalidate()
			e.start = p
		} else if e.tool == ToolCircleCount {
			q := e.clampPoint(p)
			e.circles = nextCircleNumber(e.annos)
			e.remember()
			e.annos = append(e.annos, anno{
				tool: ToolCircleCount, start: q, end: q, num: e.circles,
				col: e.col, size: e.numberSizeOrDefault(), thick: e.thick, strokeScale: e.drawScale(),
			})
			e.redo = nil
			e.compose(true)
			e.flush()
			return
		} else if e.tool == ToolText {
			if i := e.textIndexAt(p); i >= 0 {
				e.textAnno = &e.annos[i]
				e.textEditIndex = i
				e.textBackup = *e.textAnno
				e.col = e.textAnno.col
				if e.textAnno.font != "" {
					e.font = e.textAnno.font
				}
				if e.textAnno.size > 0 {
					e.textSize = e.textAnno.size
				}
				e.textCaret = e.textCaretAtX(p.X, e.textAnno)
			} else {
				q := e.clampPoint(p)
				e.textAnno = &anno{
					tool: ToolText, start: q, end: q, col: e.col,
					size: e.textSizeOrDefault(), text: "", font: e.font, strokeScale: e.drawScale(),
				}
				e.textEditIndex = -1
				e.textCaret = 0
			}
			e.textEditing = true
		} else {
			q := e.clampPoint(p)
			e.current = &anno{tool: e.tool, start: q, end: q, col: e.col, thick: e.thick, strokeScale: e.drawScale()}
			if e.tool == ToolPencil {
				e.current.points = []image.Point{q}
			}
			e.ocrInvalidate()
		}
		e.compose(true)
		e.flush()
		return
	}
	if len(e.annos) > 0 {
		e.setOCRNotice("Right-click clears the selection")
		e.composeUI()
		return
	}
	e.remember()
	e.mode = modeNew
	e.start = p
	e.sel = image.Rect(p.X, p.Y, p.X, p.Y)
	e.annos = nil
	e.redo = nil
	e.ocrInvalidate()
	e.compose(true)
	e.flush()
}

func (e *wlEditor) onMotion(x, y int) {
	e.idleInput(time.Now())
	defer e.updateCursor()
	if e.ocrPreview != nil {
		prevPt := image.Pt(e.lastX, e.lastY)
		e.lastX, e.lastY = x, y
		curPt := image.Pt(x, y)
		if e.ocrPreview.dragging || curPt.In(e.ocrNoticeRect()) {
			wasFading := ocrNoticeOpacity(time.Until(e.ocrNoticeTill)) < 255
			copyBtn := e.ocrPreviewCopyButton()
			hoverChanged := prevPt.In(copyBtn) != curPt.In(copyBtn)
			prevStart, prevEnd := e.ocrPreview.start, e.ocrPreview.end
			e.ocrPreviewMotion(x, y)
			if e.ocrPreview.start != prevStart || e.ocrPreview.end != prevEnd || hoverChanged || wasFading {
				e.composeUI()
				e.flush()
			}
		}
		return
	}
	if e.settingsOpen {
		e.lastX, e.lastY = x, y
		e.settingsHoverAt(image.Pt(x, y))
		return
	}
	if e.colorPalette != nil {
		e.lastX, e.lastY = x, y
		e.compose(true)
		e.flush()
		return
	}
	if e.pickingColor {
		e.lastX, e.lastY = x, y
		e.compose(true)
		e.flush()
		return
	}
	if e.modal {
		return
	}
	e.lastX, e.lastY = x, y
	p := image.Pt(x, y)

	if e.toolMenu {
		if e.fontOpen {
			i := e.fontRowAt(p)
			k := 0
			if i >= 0 {
				k = 11
			}
			if k != e.toolMenuHover || i != e.toolMenuHoverIdx {
				e.toolMenuHover, e.toolMenuHoverIdx = k, i
				e.compose(true)
				e.flush()
			}
			return
		}
		if e.toolMenuDrag != 0 {
			e.toolMenuApplyAt(e.toolMenuDrag, x)
		}
		k, i := e.toolMenuHit(p)
		if k != e.toolMenuHover || i != e.toolMenuHoverIdx {
			e.toolMenuHover, e.toolMenuHoverIdx = k, i
			e.barDirty = true
		}
		if e.barDirty && e.toolMenuDrag == 0 {
			e.compose(true)
			e.flush()
		}
		return
	}

	if len(e.buttons) > 0 {
		h := -1
		rects, _ := e.toolbarVisuals()
		for i, b := range e.buttons {
			if p.In(rects[i]) || p.In(b.rect) {
				h = i
				break
			}
		}
		if h != e.hover || h >= 0 {
			e.hover = h
			e.barDirty = true
		}
	}

	dirty := false
	switch e.mode {
	case modeNew:
		e.sel = normRect(e.start, p).Intersect(image.Rect(0, 0, e.w, e.h))
		e.clampSel()
		dirty = true
	case modeMove:
		bounds := image.Rect(0, 0, e.w, e.h)
		if !e.canvas.Empty() {
			bounds = e.canvas
		}
		e.sel = moveSelection(e.origSel, p.Sub(e.start), bounds)
		dirty = true
	case modeResize:
		e.sel = e.resize(e.origSel, e.handle, p)
		e.clampSel()
		dirty = true
	default:
		if e.current != nil {
			if e.tool == ToolPencil {
				q := e.clampPoint(p)
				if n := len(e.current.points); n == 0 || e.current.points[n-1] != q {
					e.current.points = append(e.current.points, q)
					dirty = true
				}
			} else {
				e.current.end = e.clampPoint(p)
				dirty = true
			}
		}
	}
	if dirty {
		e.composeSelection()
	} else if e.barDirty {
		e.composeUI()
	}
	if dirty || e.barDirty {
		e.flush()
	}
}

func (e *wlEditor) onRelease(x, y, button int) {
	e.idleInput(time.Now())
	if e.ocrPreviewRelease(x, y, button) {
		return
	}
	if e.settingsOpen {
		return
	}
	ocrChanged := e.mode != modeNone || e.current != nil
	if e.colorPalette != nil {
		return
	}
	if e.pickingColor {
		return
	}
	if e.modal {
		return
	}
	if button == 1 && e.toolMenuDrag != 0 {
		e.toolMenuDrag = 0
		e.persistSettings(true)
		return
	}
	if button != 1 {
		return
	}
	switch e.mode {
	case modeNew:
		if e.sel.Dx() < e.dp(5) || e.sel.Dy() < e.dp(5) {
			e.sel = image.Rectangle{}
		}
		e.layoutToolbar()
	case modeMove, modeResize:
		e.clampSel()
		e.layoutToolbar()
	}
	e.mode = modeNone
	if e.current != nil {
		if len(e.current.points) > 1 || e.current.end != e.current.start {
			e.remember()
			e.annos = append(e.annos, *e.current)
			e.redo = nil
		}
		e.current = nil
	}
	e.compose(true)
	e.flush()
	if ocrChanged {
		e.ocrSchedule()
	}
}

func (e *wlEditor) onKey(code uint32) {
	e.idleInput(time.Now())
	if e.sizeEdit != 0 {
		switch code {
		case 1:
			e.sizeEdit = 0
		case 28:
			e.applySelectionSize()
			e.sizeEdit = 0
		case 14:
			if len(e.sizeInput) > 0 {
				e.sizeInput = e.sizeInput[:len(e.sizeInput)-1]
			}
		default:
			if r, ok := e.keyRune(code); ok && r >= '0' && r <= '9' && len(e.sizeInput) < 6 {
				e.sizeInput += string(r)
			}
		}
		e.compose(true)
		e.flush()
		return
	}
	if e.ocrPreview != nil {
		if code == 1 {
			e.closeOCRPreview()
			return
		}
		e.restartOCRNoticeTimer()
		e.composeUI()
		e.flush()
		return
	}
	if e.settingsOpen {
		e.settingsKey(code)
		return
	}
	if e.colorPalette != nil {
		e.paletteKey(code)
		return
	}
	if e.pickingColor {
		if code == 1 {
			e.cancelColorPicker()
		} else if code == 28 {
			e.acceptPickedColor(image.Pt(e.lastX, e.lastY))
		}
		return
	}
	if e.modal {
		return
	}
	if e.fontOpen {
		switch code {
		case 1:
			e.fontOpen = false
			e.compose(true)
			e.flush()
		case 103:
			e.scrollFonts(-3)
		case 108:
			e.scrollFonts(3)
		case 28:
			if e.toolMenuHover == 11 && e.toolMenuHoverIdx >= 0 {
				e.applyFontIndex(e.toolMenuHoverIdx)
			}
		}
		return
	}
	if e.textEditing {
		if e.ctrl && (code == 44 || code == 21) {
			e.commitText()
			if code == 21 || e.shift {
				e.redoLast()
			} else {
				e.undo()
			}
			e.compose(true)
			e.flush()
			return
		}
		redraw := func() {
			e.compose(true)
			e.flush()
		}
		textLen := func() int {
			if e.textAnno == nil {
				return 0
			}
			return len([]rune(e.textAnno.text))
		}
		clampCaret := func() int {
			n := textLen()
			if e.textCaret < 0 {
				e.textCaret = 0
			}
			if e.textCaret > n {
				e.textCaret = n
			}
			return e.textCaret
		}
		switch code {
		case 1:
			if e.textAnno != nil && e.textEditIndex >= 0 {
				*e.textAnno = e.textBackup
			}
			e.textAnno = nil
			e.textEditing = false
			e.textEditIndex = -1
			e.textBackup = anno{}
			e.textCaret = 0
			e.ocrSchedule()
			redraw()
			return
		case 28:
			e.commitText()
			redraw()
			return
		case 14:
			if e.textAnno != nil {
				r := []rune(e.textAnno.text)
				c := clampCaret()
				if c > 0 {
					r = append(r[:c-1], r[c:]...)
					e.textAnno.text = string(r)
					e.textCaret = c - 1
					e.barDirty = true
					e.ocrSchedule()
					redraw()
				}
			}
			return
		case 111:
			if e.textAnno != nil {
				r := []rune(e.textAnno.text)
				c := clampCaret()
				if c < len(r) {
					r = append(r[:c], r[c+1:]...)
					e.textAnno.text = string(r)
					e.barDirty = true
					e.ocrSchedule()
					redraw()
				}
			}
			return
		case 105:
			if c := clampCaret(); c > 0 {
				e.textCaret = c - 1
			}
			redraw()
			return
		case 106:
			if c := clampCaret(); c < textLen() {
				e.textCaret = c + 1
			}
			redraw()
			return
		case 102:
			e.textCaret = 0
			redraw()
			return
		case 107:
			e.textCaret = textLen()
			redraw()
			return
		}
		if r, ok := e.keyRune(code); ok && e.textAnno != nil && !e.ctrl {
			rs := []rune(e.textAnno.text)
			c := clampCaret()
			rs = append(rs, 0)
			copy(rs[c+1:], rs[c:])
			rs[c] = r
			e.textAnno.text = string(rs)
			e.textCaret = c + 1
			e.barDirty = true
			e.ocrSchedule()
			redraw()
		}
		return
	}

	switch code {
	case 104:
		e.toolbarPage--
		e.hover = -1
	case 109:
		e.toolbarPage++
		e.hover = -1
	case 57:
		if e.sel.Empty() {
			e.err = errChooseWindow
			e.done = true
			return
		}
	case 1:
		if e.toolMenu {
			e.closeToolMenu()
			break
		}
		e.err = ErrCancelled
		e.done = true
	case 28:
		e.export(ActionCopy)
	case 44:
		if e.ctrl {
			if e.shift {
				e.redoLast()
			} else {
				e.undo()
			}
		}
	case 21:
		if e.ctrl {
			e.redoLast()
		}
	case 20:
		e.closeToolMenu()
		e.tool = ToolText
	case 46:
		if e.ctrl {
			e.export(ActionCopy)
		}
	case 31:
		if e.ctrl {
			e.saveAs()
		}
	case 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13:
		e.closeToolMenu()
		index := int(code) - 2
		for _, button := range e.toolbarItems() {
			if button.kind != 0 {
				continue
			}
			if index == 0 {
				e.tool = button.tool
				break
			}
			index--
		}
		e.barDirty = true
	}
	e.compose(true)
	e.flush()
}

type editorSnapshot struct {
	sel   image.Rectangle
	annos []anno
}

func (e *wlEditor) snapshot() editorSnapshot {
	return editorSnapshot{e.sel, append([]anno(nil), e.annos...)}
}
func (e *wlEditor) pushHistory(s editorSnapshot) {
	e.history = append(e.history, s)
	if len(e.history) > 100 {
		copy(e.history, e.history[len(e.history)-100:])
		e.history = e.history[:100]
	}
}
func (e *wlEditor) remember() {
	e.pushHistory(e.snapshot())
	e.redo = nil
}
func (e *wlEditor) restore(s editorSnapshot) {
	e.sel, e.annos = s.sel, append([]anno(nil), s.annos...)
	e.textAnno, e.current = nil, nil
	e.textEditing = false
	e.mode = modeNone
	e.layoutToolbar()
}
func (e *wlEditor) undo() {
	e.commitText()
	if len(e.history) == 0 {
		return
	}
	e.redo = append(e.redo, e.snapshot())
	last := len(e.history) - 1
	e.restore(e.history[last])
	e.history = e.history[:last]
	e.ocrSchedule()
}
func (e *wlEditor) redoLast() {
	e.commitText()
	if len(e.redo) == 0 {
		return
	}
	e.pushHistory(e.snapshot())
	last := len(e.redo) - 1
	e.restore(e.redo[last])
	e.redo = e.redo[:last]
	e.ocrSchedule()
}

func (e *wlEditor) commitText() {
	if !e.textEditing {
		return
	}
	defer e.ocrSchedule()
	a := e.textAnno
	idx := e.textEditIndex
	if a != nil {
		if idx >= 0 && idx < len(e.annos) {
			before := e.snapshot()
			before.annos[idx] = e.textBackup
			if !reflect.DeepEqual(before.annos[idx], *a) {
				e.pushHistory(before)
				e.redo = nil
			}
		} else if a.text != "" {
			e.remember()
		}
	}
	switch {
	case a != nil && a.text != "":
		if idx < 0 {
			e.annos = append(e.annos, *a)
		}
	case a != nil && idx >= 0 && idx < len(e.annos):
		e.annos = append(e.annos[:idx], e.annos[idx+1:]...)
	}
	e.textAnno = nil
	e.textEditing = false
	e.textEditIndex = -1
	e.textBackup = anno{}
	e.textCaret = 0
}

func (e *wlEditor) clampSel() {
	bounds := image.Rect(0, 0, e.w, e.h)
	if !e.canvas.Empty() {
		bounds = e.canvas
	}
	e.sel = e.sel.Intersect(bounds)
}

func (e *wlEditor) clampPoint(p image.Point) image.Point {
	if e.sel.Empty() {
		return p
	}
	if p.X < e.sel.Min.X {
		p.X = e.sel.Min.X
	}
	if p.Y < e.sel.Min.Y {
		p.Y = e.sel.Min.Y
	}
	if p.X > e.sel.Max.X-1 {
		p.X = e.sel.Max.X - 1
	}
	if p.Y > e.sel.Max.Y-1 {
		p.Y = e.sel.Max.Y - 1
	}
	return p
}

func (e *wlEditor) hitHandle(p image.Point) int {
	if e.sel.Empty() {
		return -1
	}
	g := e.dp(10)
	points := handlePoints(e.sel)
	for _, i := range []int{0, 2, 4, 6} {
		h := points[i]
		if abs(p.X-h.X) <= g && abs(p.Y-h.Y) <= g {
			return i
		}
	}
	r := e.sel
	if p.X >= r.Min.X && p.X <= r.Max.X {
		if abs(p.Y-r.Min.Y) <= g {
			return 1
		}
		if abs(p.Y-r.Max.Y) <= g {
			return 5
		}
	}
	if p.Y >= r.Min.Y && p.Y <= r.Max.Y {
		if abs(p.X-r.Max.X) <= g {
			return 3
		}
		if abs(p.X-r.Min.X) <= g {
			return 7
		}
	}
	return -1
}

func (e *wlEditor) resize(r image.Rectangle, h int, p image.Point) image.Rectangle {
	x0, y0, x1, y1 := r.Min.X, r.Min.Y, r.Max.X, r.Max.Y
	switch h {
	case 0:
		x0, y0 = p.X, p.Y
	case 1:
		y0 = p.Y
	case 2:
		x1, y0 = p.X, p.Y
	case 3:
		x1 = p.X
	case 4:
		x1, y1 = p.X, p.Y
	case 5:
		y1 = p.Y
	case 6:
		x0, y1 = p.X, p.Y
	case 7:
		x0 = p.X
	}
	return normRect(image.Pt(x0, y0), image.Pt(x1, y1))
}

func (e *wlEditor) dp(n int) int {
	return max(1, int(math.Round(float64(n)*e.drawScale())))
}

func (e *wlEditor) compose(withUI bool) {
	if withUI && e.display != nil && e.presented {
		e.layoutToolbar()
		e.needsRedraw = true
		e.fullRedraw = true
		e.requestFrame()
		return
	}
	e.composeNow(withUI)
}

func (e *wlEditor) composeNow(withUI bool) {
	if e.frame == nil {
		return
	}
	if withUI {
		defer func() { e.lastUIBounds = e.uiBounds(); e.lastSelection = e.sel }()
	}
	if withUI {
		e.frameChanged = true
	}
	draw.Draw(e.frame, e.frame.Bounds(), e.dim, e.frame.Bounds().Min, draw.Src)
	if e.sel.Empty() {
		if withUI {
			e.drawHint(e.frame)
			e.drawColorPicker(e.frame)
		}
		return
	}
	r := e.sel.Intersect(e.frame.Bounds())
	draw.Draw(e.frame, r, e.bright, r.Min, draw.Src)
	for i := range e.annos {
		if e.textEditing && i == e.textEditIndex {
			continue
		}
		e.drawAnno(e.frame, &e.annos[i])
	}
	if e.current != nil {
		e.drawAnno(e.frame, e.current)
	}
	if e.textAnno != nil {
		e.drawAnno(e.frame, e.textAnno)
	}
	if !withUI {
		return
	}
	e.drawSizeHint(e.frame)
	e.layoutToolbar()
	e.advanceMotion()
	rp := e.sel
	drawRectOutline(e.frame, rp.Inset(-e.dp(2)), e.dp(1), color.RGBA{0, 0, 0, 180})
	drawRectOutline(e.frame, rp, e.dp(1), colWhite)
	e.drawSelectionSize(e.frame)
	for _, p := range handlePoints(e.sel) {
		g := e.dp(5)
		g2 := e.dp(3)
		fillRect(e.frame, image.Rect(p.X-g, p.Y-g, p.X+g, p.Y+g), colWhite)
		fillRect(e.frame, image.Rect(p.X-g2, p.Y-g2, p.X+g2, p.Y+g2), color.RGBA{0x20, 0x20, 0x20, 255})
	}
	e.drawToolbar(e.frame)
	e.drawToolMenu(e.frame)
	e.drawTooltip(e.frame)
	e.drawColorPicker(e.frame)
	e.drawColorPalette(e.frame)
	e.drawOCRNotice(e.frame)
	e.drawIdleWarning(e.frame)
	if e.captureWarning != "" {
		for i, line := range strings.Split(e.captureWarning, "\n") {
			drawText(e.frame, line, image.Pt(e.dp(24), e.dp(75+24*i)), colWhite, e.dp(16))
		}
	}
	if e.keyboardWarning != "" {
		drawText(e.frame, e.keyboardWarning, image.Pt(e.dp(24), e.h-e.dp(24)), colWhite, e.dp(14))
	}
	e.drawSettingsPanel(e.frame)
}

func (e *wlEditor) drawAnno(dst *image.RGBA, a *anno) {
	thick := a.thick
	if thick <= 0 {
		thick = max(1, e.thick)
	}
	density := e.annoScale(a)
	dp := func(n int) int { return max(1, int(math.Round(float64(n)*density))) }
	th := dp(thick)
	switch a.tool {
	case ToolRect:
		drawRectOutline(dst, normRect(a.start, a.end), th, a.col)
	case ToolEllipse:
		drawEllipse(dst, normRect(a.start, a.end), th, a.col)
	case ToolLine:
		drawLine(dst, a.start, a.end, th, a.col)
	case ToolArrow:
		drawArrowAtScale(dst, a.start, a.end, a.col, thick, density)
	case ToolPencil:
		for i := 1; i < len(a.points); i++ {
			drawLine(dst, a.points[i-1], a.points[i], th, a.col)
		}
	case ToolMarker:
		c := a.col
		c.A = markerOpacity
		drawMarker(dst, a.start, a.end, dp(thick*2+8), c)
	case ToolText:
		sz := a.size
		if sz <= 0 {
			sz = 20
		}
		sz = dp(sz)
		family := a.font
		if family == "" {
			family = e.font
		}
		drawText(dst, a.text, a.start, a.col, sz, family)
		if e.textEditing && a == e.textAnno {
			runes := []rune(a.text)
			caret := e.textCaret
			if caret < 0 {
				caret = 0
			}
			if caret > len(runes) {
				caret = len(runes)
			}
			w := textWidthFont(string(runes[:caret]), sz, family)
			cx := a.start.X + w
			drawLine(dst, image.Pt(cx, a.start.Y-sz),
				image.Pt(cx, a.start.Y+dp(4)), dp(2), a.col)
		}
	case ToolPixelate:
		if e.pix == nil {
			e.pix = pixelateRGBA(e.bright, dp(14))
		}
		r := normRect(a.start, a.end).Intersect(dst.Bounds())
		if !r.Empty() {
			draw.Draw(dst, r, e.pix, r.Min, draw.Src)
		}
	case ToolInvert:
		r := normRect(a.start, a.end).Intersect(dst.Bounds())
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				o := dst.PixOffset(x, y)
				dst.Pix[o] = 255 - dst.Pix[o]
				dst.Pix[o+1] = 255 - dst.Pix[o+1]
				dst.Pix[o+2] = 255 - dst.Pix[o+2]
			}
		}
	case ToolCircleCount:
		ns := a.size
		if ns <= 0 {
			ns = e.numberSizeOrDefault()
		}
		size := dp(ns)
		rad := dp(thick*4 + 8)
		if half := textWidthSize(fmt.Sprintf("%d", a.num), size)/2 + dp(3); half > rad {
			rad = half
		}
		if half := size/2 + dp(3); half > rad {
			rad = half
		}
		fillCircleAA(dst, a.start.X, a.start.Y, rad, a.col)
		drawNumber(dst, a.num, a.start, colWhite, size)
	}
}

func drawArrow(dst *image.RGBA, start, end image.Point, c color.RGBA, thick, scale int) {
	drawArrowAtScale(dst, start, end, c, thick, float64(scale))
}

func drawArrowAtScale(dst *image.RGBA, start, end image.Point, c color.RGBA, thick int, scale float64) {
	if scale < 1 {
		scale = 1
	}
	if thick < 1 {
		thick = 1
	}
	dx := float64(end.X - start.X)
	dy := float64(end.Y - start.Y)
	dist := math.Hypot(dx, dy)
	if dist < 1 {
		return
	}
	ux, uy := dx/dist, dy/dist
	th := float64(thick) * scale
	headLen := float64(thick*4+18) * float64(scale)
	if headLen > dist {
		headLen = dist
	}
	halfW := float64(thick*2+2) * float64(scale)
	if halfW > headLen*0.9 {
		halfW = headLen * 0.9
	}
	baseX := float64(end.X) - ux*headLen
	baseY := float64(end.Y) - uy*headLen
	shaftX := baseX + ux*th*0.5
	shaftY := baseY + uy*th*0.5
	drawLine(dst, start,
		image.Pt(int(math.Round(shaftX)), int(math.Round(shaftY))),
		int(math.Round(th)), c)
	p1 := image.Pt(int(math.Round(baseX-uy*halfW)), int(math.Round(baseY+ux*halfW)))
	p2 := image.Pt(int(math.Round(baseX+uy*halfW)), int(math.Round(baseY-ux*halfW)))
	fillTriangle(dst, end, p1, p2, c)
}

func fillTriangle(dst *image.RGBA, a, b, c image.Point, col color.RGBA) {
	bounds := dst.Bounds()
	minX := min(a.X, b.X, c.X)
	maxX := max(a.X, b.X, c.X)
	minY := min(a.Y, b.Y, c.Y)
	maxY := max(a.Y, b.Y, c.Y)
	for y := max(minY, bounds.Min.Y); y <= min(maxY, bounds.Max.Y-1); y++ {
		for x := max(minX, bounds.Min.X); x <= min(maxX, bounds.Max.X-1); x++ {
			hits := 0
			for sy := 0; sy < 2; sy++ {
				for sx := 0; sx < 2; sx++ {
					px := float64(x) + 0.25 + float64(sx)*0.5
					py := float64(y) + 0.25 + float64(sy)*0.5
					if pointInTriangle(px, py, a, b, c) {
						hits++
					}
				}
			}
			if hits == 0 {
				continue
			}
			cc := col
			cc.A = uint8(255 * hits / 4)
			blendPixel(dst, x, y, cc)
		}
	}
}

func pointInTriangle(px, py float64, a, b, c image.Point) bool {
	d1 := edge(px, py, a, b)
	d2 := edge(px, py, b, c)
	d3 := edge(px, py, c, a)
	neg := d1 < 0 || d2 < 0 || d3 < 0
	pos := d1 > 0 || d2 > 0 || d3 > 0
	return !(neg && pos)
}

func edge(px, py float64, a, b image.Point) float64 {
	return (px-float64(b.X))*(float64(a.Y)-float64(b.Y)) -
		(float64(a.X)-float64(b.X))*(py-float64(b.Y))
}

func (e *wlEditor) drawHint(dst *image.RGBA) {
	msg := "Drag to select an area. Space or right-click to select a window. Esc - cancel"
	size := e.dp(20)
	x := (e.w - textWidthSize(msg, size)) / 2
	drawText(dst, msg, image.Pt(x, e.h/2), colWhite, size)
}

func (e *wlEditor) renderPNG() ([]byte, error) {
	if e.original != nil {
		e.commitText()
		return e.renderOriginalPNG()
	}
	if e.sel.Empty() {
		return nil, fmt.Errorf("no area selected")
	}
	e.commitText()
	bounds := e.sel.Intersect(image.Rect(0, 0, e.w, e.h))
	if bounds.Empty() {
		return nil, fmt.Errorf("selected area is outside the image")
	}
	tmp := image.NewRGBA(bounds)
	saved := e.frame
	e.frame = tmp
	e.compose(false)
	e.frame = saved
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, tmp); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func parseColor(s string) (color.RGBA, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if strings.HasPrefix(s, "rgb(") || strings.HasPrefix(s, "rgba(") {
		open := strings.IndexByte(s, '(')
		close := strings.LastIndexByte(s, ')')
		if open < 0 || close < open {
			return color.RGBA{}, false
		}
		parts := strings.Split(s[open+1:close], ",")
		if len(parts) < 3 {
			return color.RGBA{}, false
		}
		var v [3]uint8
		for i := 0; i < 3; i++ {
			n, err := strconv.Atoi(strings.TrimSpace(parts[i]))
			if err != nil || n < 0 || n > 255 {
				return color.RGBA{}, false
			}
			v[i] = uint8(n)
		}
		return color.RGBA{v[0], v[1], v[2], 255}, true
	}
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return color.RGBA{}, false
	}
	n, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.RGBA{}, false
	}
	return color.RGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}, true
}

func (e *wlEditor) showSizeHint() {
	e.sizeHintUntil = time.Now().Add(1200 * time.Millisecond)
	e.sizeHintPos = image.Pt(e.lastX, e.lastY)
	until := e.sizeHintUntil
	e.after(1200*time.Millisecond, func() {
		if e.sizeHintUntil == until {
			e.compose(true)
			e.flush()
		}
	})
}

func (e *wlEditor) drawSizeHint(dst *image.RGBA) {
	if time.Now().After(e.sizeHintUntil) {
		return
	}
	txt := fmt.Sprintf("%d", e.thick)
	if e.tool == ToolText {
		txt = fmt.Sprintf("%d", e.textSize)
	}
	bx := e.sizeHintPos.X + e.dp(18)
	by := e.sizeHintPos.Y + e.dp(18)
	r := image.Rect(bx, by, bx+e.dp(54), by+e.dp(38))
	fillRoundRect(dst, r, e.dp(8), color.RGBA{0x1d, 0x1e, 0x21, 0xf2})
	drawText(dst, txt, image.Pt(bx+e.dp(18), by+e.dp(26)), colWhite, e.dp(20))
}

func (e *wlEditor) saveAs() {
	if err := e.savePNG(); err != nil && !errors.Is(err, ErrCancelled) {
		fmt.Fprintf(os.Stderr, "goshot: save screenshot: %v\n", err)
		e.setOCRNotice("Failed to save screenshot: " + err.Error())
		e.composeUI()
	}
}

func (e *wlEditor) savePNG() error {
	if e.sel.Empty() {
		e.setOCRNotice("Select an area first")
		e.composeUI()
		return nil
	}
	if !zenityAvailable() {
		data, err := e.renderPNG()
		if err != nil {
			return err
		}
		if err := os.MkdirAll(picturesDir(), 0755); err != nil {
			return err
		}
		path, err := writeUniqueFile(filepath.Join(picturesDir(), defaultName()), data)
		if err != nil {
			return err
		}
		e.savedNotice(path)
		return nil
	}
	def := filepath.Join(picturesDir(), defaultName())
	out, err := e.modalOutput(exec.Command("zenity", "--file-selection", "--save", "--confirm-overwrite",
		"--title=Save screenshot", "--file-filter=PNG images | *.png *.PNG", "--filename="+def))
	if err != nil {
		var exitErr *exec.ExitError
		if errors.Is(err, ErrCancelled) || (errors.As(err, &exitErr) && exitErr.ExitCode() == 1) {
			return ErrCancelled
		}
		return fmt.Errorf("open save dialog: %w", err)
	}
	path := strings.TrimSpace(string(out))
	if path == "" {
		return ErrCancelled
	}
	if !strings.EqualFold(filepath.Ext(path), ".png") {
		path += ".png"
		if _, err := os.Stat(path); err == nil {
			_, err = e.modalOutput(exec.Command("zenity", "--question", "--title=Replace screenshot?",
				"--text=The PNG file already exists. Replace it?", "--no-markup"))
			if err != nil {
				var exitErr *exec.ExitError
				if errors.Is(err, ErrCancelled) || (errors.As(err, &exitErr) && exitErr.ExitCode() == 1) {
					return ErrCancelled
				}
				return fmt.Errorf("confirm overwrite: %w", err)
			}
		}
	}
	data, err := e.renderPNG()
	if err != nil {
		return fmt.Errorf("render screenshot: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create screenshot directory: %w", err)
	}
	if err := atomicSavePNG(path, data); err != nil {
		return fmt.Errorf("write screenshot: %w", err)
	}
	e.savedNotice(path)
	return nil
}

func (e *wlEditor) savedNotice(path string) {
	fmt.Fprintf(os.Stderr, "goshot: saved %s\n", path)
	e.setOCRNotice("Saved " + path)
	e.composeUI()
}
func (e *wlEditor) export(action editAction) {
	if e.sel.Empty() {
		return
	}
	data, err := e.renderPNG()
	if err != nil {
		fmt.Fprintf(os.Stderr, "goshot: render screenshot: %v\n", err)
		e.setOCRNotice("Failed to render screenshot")
		e.composeUI()
		return
	}
	if action == ActionCopy {
		copyFn := e.copyCapture
		if copyFn == nil {
			copyFn = func(data []byte) error { return copyPNG(context.Background(), data) }
		}
		if err := copyFn(data); err != nil {
			fmt.Fprintf(os.Stderr, "goshot: copy screenshot: %v\n", err)
			e.setOCRNotice("Failed to copy screenshot")
			e.composeUI()
			return
		}
		action = ActionExternal
	}
	e.result = data
	e.action = action
	e.done = true
}

func zenityAvailable() bool {
	_, err := exec.LookPath("zenity")
	return err == nil
}

func startPin(data []byte) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "pin", "-")
	return startPinCommand(data, cmd)
}
func startPinCommand(data []byte, cmd *exec.Cmd) error {
	input, output, err := os.Pipe()
	if err != nil {
		return err
	}
	defer input.Close()
	defer output.Close()
	ready, signal, err := os.Pipe()
	if err != nil {
		return err
	}
	defer ready.Close()
	defer signal.Close()
	cmd.Stdin = input
	cmd.ExtraFiles = []*os.File{signal}
	cmd.Env = append(os.Environ(), "GOSHOT_PIN_READY=1")
	if err := cmd.Start(); err != nil {
		return err
	}
	input.Close()
	signal.Close()
	deadline := time.Now().Add(10 * time.Second)
	_ = output.SetWriteDeadline(deadline)
	_ = ready.SetReadDeadline(deadline)
	_, err = output.Write(data)
	output.Close()
	if err == nil {
		var ack [1]byte
		_, err = ready.Read(ack[:])
		if err == nil && ack[0] != '1' {
			err = fmt.Errorf("Pin did not accept screenshot")
		}
	}
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func (e *wlEditor) openPin() {
	data, err := e.renderPNG()
	if err == nil {
		launch := e.pinLauncher
		if launch == nil {
			launch = startPin
		}
		err = launch(data)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "goshot: open Pin: %v\n", err)
		e.setOCRNotice("Failed to open Pin")
		e.composeUI()
		return
	}
	e.result, e.action, e.done = data, ActionExternal, true
}

func (e *wlEditor) flush() {
	if e.recordingHidden {
		return
	}
	if e.needsRedraw {
		return
	}
	e.scheduleMotion()
	e.prepareDamage()
	for _, s := range e.screens {
		if !s.configured {
			continue
		}
		if s.damage.Empty() {
			continue
		}
		if !s.released {
			s.dirty = true
			continue
		}
		copyNativeDamage(s.shmData, e.xrgbFrame, e.frame, s.rect, s.damage)
		_ = s.surface.Attach(s.shmBuf, 0, 0)
		r := s.damage.Sub(s.rect.Min)
		_ = s.surface.DamageBuffer(int32(r.Min.X), int32(r.Min.Y), int32(r.Dx()), int32(r.Dy()))
		s.damage = image.Rectangle{}
		_ = s.surface.Commit()
		s.released = false
		e.presented = true
		s.dirty = false
	}
	e.barDirty = false
}

func drawIconUncached(dst *image.RGBA, kind iconKind, cx, cy, size int, col color.RGBA) {
	if a := iconAssets()[kind]; a != nil {
		if a.badge {
			r := image.Rect(cx-size/2, cy-size/2, cx-size/2+size, cy-size/2+size)
			drawBadge(dst, a, r)
		} else {
			drawIconPNG(dst, a.img, cx, cy, size, col)
		}
		return
	}
	const ss = 4
	pad := 2 * ss
	w := size*ss + 2*pad
	tmp := image.NewRGBA(image.Rect(0, 0, w, w))
	r := size * ss / 2
	drawIconRaw(tmp, kind, w/2, w/2, r, col)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var sr, sg, sb, sa int
			for dy := 0; dy < ss; dy++ {
				for dx := 0; dx < ss; dx++ {
					o := tmp.PixOffset(pad+x*ss+dx, pad+y*ss+dy)
					sr += int(tmp.Pix[o])
					sg += int(tmp.Pix[o+1])
					sb += int(tmp.Pix[o+2])
					sa += int(tmp.Pix[o+3])
				}
			}
			a := sa / (ss * ss)
			if a == 0 {
				continue
			}
			blendPixel(dst, cx-size/2+x, cy-size/2+y, color.RGBA{
				uint8(min(255, sr*255/(ss*ss)/a)), uint8(min(255, sg*255/(ss*ss)/a)), uint8(min(255, sb*255/(ss*ss)/a)), uint8(a)})
		}
	}
}

func drawIconRaw(dst *image.RGBA, kind iconKind, cx, cy, r int, col color.RGBA) {
	t := int(math.Max(2, float64(r)*0.16))
	pt := func(fx, fy float64) image.Point {
		return image.Pt(cx+int(fx*float64(r)), cy+int(fy*float64(r)))
	}
	switch kind {
	case icoBarcode:
		cell := max(1, 2*r/7)
		origin := image.Pt(cx-7*cell/2, cy-7*cell/2)
		for y, row := range []string{"1110111", "1010101", "1110111", "0001000", "1110111", "1010010", "1110101"} {
			for x, bit := range row {
				if bit == '1' {
					fillRect(dst, image.Rect(origin.X+x*cell, origin.Y+y*cell, origin.X+(x+1)*cell, origin.Y+(y+1)*cell), col)
				}
			}
		}
	case icoOCR:
		a := pt(-0.5, -0.5)
		b := pt(0.5, 0.5)
		corner := int(float64(r) * 0.24)
		drawLine(dst, a, image.Pt(a.X+corner, a.Y), t, col)
		drawLine(dst, a, image.Pt(a.X, a.Y+corner), t, col)
		drawLine(dst, image.Pt(b.X, a.Y), image.Pt(b.X-corner, a.Y), t, col)
		drawLine(dst, image.Pt(b.X, a.Y), image.Pt(b.X, a.Y+corner), t, col)
		drawLine(dst, image.Pt(a.X, b.Y), image.Pt(a.X+corner, b.Y), t, col)
		drawLine(dst, image.Pt(a.X, b.Y), image.Pt(a.X, b.Y-corner), t, col)
		drawLine(dst, b, image.Pt(b.X-corner, b.Y), t, col)
		drawLine(dst, b, image.Pt(b.X, b.Y-corner), t, col)
		drawLine(dst, pt(-0.28, -0.18), pt(0.28, -0.18), t, col)
		drawLine(dst, pt(0, -0.18), pt(0, 0.3), t, col)
	case icoSettings:
		drawCircleRing(dst, cx, cy, r*3/5, t, col)
		drawCircleRing(dst, cx, cy, r*2/5, max(1, t/2), col)
		for i := 0; i < 8; i++ {
			ang := float64(i) * math.Pi / 4
			inner := pt(0.6*math.Cos(ang), 0.6*math.Sin(ang))
			outer := pt(0.85*math.Cos(ang), 0.85*math.Sin(ang))
			drawLine(dst, inner, outer, t, col)
		}
	case icoPrev, icoNext:
		sign := 1
		if kind == icoPrev {
			sign = -1
		}
		drawLine(dst, image.Pt(cx-sign*r/2, cy-r/2), image.Pt(cx+sign*r/2, cy), max(1, r/5), col)
		drawLine(dst, image.Pt(cx+sign*r/2, cy), image.Pt(cx-sign*r/2, cy+r/2), max(1, r/5), col)
	case icoPencil:
		drawLine(dst, pt(-0.62, 0.62), pt(0.5, -0.5), t, col)
		drawLine(dst, pt(-0.62, 0.62), pt(-0.42, 0.28), t*2, col)
	case icoLine:
		drawLine(dst, pt(-0.6, 0.6), pt(0.6, -0.6), t, col)
	case icoArrow:
		drawLine(dst, pt(-0.62, 0.62), pt(0.55, -0.55), t, col)
		drawLine(dst, pt(0.55, -0.55), pt(0.05, -0.42), t, col)
		drawLine(dst, pt(0.55, -0.55), pt(0.42, -0.05), t, col)
	case icoRect:
		dr := pt(-0.55, -0.5)
		dr2 := pt(0.55, 0.5)
		drawRectOutline(dst, image.Rect(dr.X, dr.Y, dr2.X, dr2.Y), t, col)
	case icoEllipse:
		drawCircleRing(dst, cx, cy, r*3/5, t, col)
	case icoMarker:
		drawLine(dst, pt(-0.5, 0.5), pt(0.42, -0.55), t*3, col)
	case icoText:
		drawLine(dst, pt(-0.5, -0.52), pt(0.5, -0.52), t, col)
		drawLine(dst, pt(0, -0.52), pt(0, 0.55), t, col)
	case icoPixelate:
		half := int(float64(r) * 0.36)
		gap := int(float64(r) * 0.08)
		for i := 0; i < 2; i++ {
			for j := 0; j < 2; j++ {
				x0 := cx - half - gap/2 + i*(half+gap)
				y0 := cy - half - gap/2 + j*(half+gap)
				rect := image.Rect(x0, y0, x0+half, y0+half)
				if (i+j)%2 == 0 {
					fillRect(dst, rect, col)
				} else {
					drawRectOutline(dst, rect, t/2+1, col)
				}
			}
		}
	case icoUndo:
		arc(dst, cx, cy, r*3/5, t, col, 0.15*math.Pi, 1.35*math.Pi)
		p := pt(-0.6, -0.12)
		drawLine(dst, p, image.Pt(p.X-int(float64(r)*0.34), p.Y), t, col)
		drawLine(dst, p, image.Pt(p.X, p.Y-int(float64(r)*0.34)), t, col)
	case icoRedo:
		arc(dst, cx, cy, r*3/5, t, col, -1.35*math.Pi, -0.15*math.Pi)
		p := pt(0.6, -0.12)
		drawLine(dst, p, image.Pt(p.X+int(float64(r)*0.34), p.Y), t, col)
		drawLine(dst, p, image.Pt(p.X, p.Y-int(float64(r)*0.34)), t, col)
	case icoCopy:
		a := pt(-0.55, -0.55)
		b := pt(0.2, 0.2)
		drawRectOutline(dst, image.Rect(a.X, a.Y, b.X, b.Y), t, col)
		a = pt(-0.2, -0.2)
		b = pt(0.55, 0.55)
		drawRectOutline(dst, image.Rect(a.X, a.Y, b.X, b.Y), t, col)
	case icoSave:
		a := pt(-0.52, -0.55)
		b := pt(0.52, 0.55)
		drawRectOutline(dst, image.Rect(a.X, a.Y, b.X, b.Y), t, col)
		fillRect(dst, image.Rect(a.X+int(float64(r)*0.16), a.Y+t, b.X-int(float64(r)*0.16), a.Y+int(float64(r)*0.26)), col)
		fillRect(dst, image.Rect(a.X+int(float64(r)*0.24), b.Y-int(float64(r)*0.34), b.X-int(float64(r)*0.24), b.Y-t), col)
		drawRectOutline(dst, image.Rect(a.X+int(float64(r)*0.3), b.Y-int(float64(r)*0.3), b.X-int(float64(r)*0.3), b.Y-int(float64(r)*0.12)), 1, colBar)
	case icoCancel:
		drawLine(dst, pt(-0.5, -0.5), pt(0.5, 0.5), t, col)
		drawLine(dst, pt(0.5, -0.5), pt(-0.5, 0.5), t, col)
	case icoSelection:
		a := pt(-0.52, -0.52)
		b := pt(0.52, 0.52)
		dashLine(dst, a, image.Pt(b.X, a.Y), t, col)
		dashLine(dst, b, image.Pt(a.X, b.Y), t, col)
		dashLine(dst, image.Pt(a.X, b.Y), a, t, col)
		dashLine(dst, image.Pt(b.X, a.Y), b, t, col)
	case icoInvert:
		a := pt(-0.52, -0.52)
		b := pt(0.52, 0.52)
		drawRectOutline(dst, image.Rect(a.X, a.Y, b.X, b.Y), t, col)
		for yy := a.Y; yy < b.Y; yy++ {
			for xx := a.X; xx < b.X; xx++ {
				if (xx - a.X) < (yy - a.Y) {
					blendPixel(dst, xx, yy, col)
				}
			}
		}
	case icoCircleCount:
		drawCircleRing(dst, cx, cy, r*3/5, t, col)
		drawLine(dst, pt(-0.05, -0.3), pt(-0.05, 0.3), t, col)
		drawLine(dst, pt(-0.22, -0.3), pt(-0.05, -0.3), t, col)
	case icoMove:
		drawLine(dst, pt(-0.55, 0), pt(0.55, 0), t, col)
		drawLine(dst, pt(0, -0.55), pt(0, 0.55), t, col)
		for _, d := range []image.Point{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			tip := pt(float64(d.X)*0.6, float64(d.Y)*0.6)
			bx := tip.X - d.X*r*30/100
			by := tip.Y - d.Y*r*30/100
			drawLine(dst, tip, image.Pt(bx-d.Y*r*18/100, by-d.X*r*18/100), t, col)
			drawLine(dst, tip, image.Pt(bx+d.Y*r*18/100, by+d.X*r*18/100), t, col)
		}
	case icoPin:
		head := pt(-0.12, -0.3)
		fillCircleAA(dst, head.X, head.Y, int(float64(r)*0.22), col)
		drawLine(dst, pt(-0.02, -0.1), pt(0.5, 0.55), t, col)
		drawLine(dst, pt(-0.45, 0.0), pt(0.14, 0.0), t, col)
	case icoPlus:
		drawLine(dst, pt(-0.45, 0), pt(0.45, 0), t, col)
		drawLine(dst, pt(0, -0.45), pt(0, 0.45), t, col)
	case icoMinus:
		drawLine(dst, pt(-0.45, 0), pt(0.45, 0), t, col)
	case icoPicker:
		drawLine(dst, pt(-0.58, 0.58), pt(-0.34, 0.34), t*2, col)
		drawLine(dst, pt(-0.3, 0.3), pt(0.28, -0.28), t, col)
		drawLine(dst, pt(0.2, -0.2), pt(0.46, -0.46), t*2, col)
		drawLine(dst, pt(0.04, -0.34), pt(0.34, -0.04), t, col)
	}
}

func arc(dst *image.RGBA, cx, cy, r, t int, col color.RGBA, a0, a1 float64) {
	steps := int(math.Abs(a1-a0)*float64(r)) / 2
	if steps < 24 {
		steps = 24
	}
	var prev image.Point
	for i := 0; i <= steps; i++ {
		a := a0 + (a1-a0)*float64(i)/float64(steps)
		p := image.Pt(cx+int(float64(r)*math.Cos(a)), cy+int(float64(r)*math.Sin(a)))
		if i > 0 {
			drawLine(dst, prev, p, t, col)
		}
		prev = p
	}
}

func handlePoints(r image.Rectangle) []image.Point {
	return []image.Point{
		{X: r.Min.X, Y: r.Min.Y}, {X: (r.Min.X + r.Max.X) / 2, Y: r.Min.Y}, {X: r.Max.X, Y: r.Min.Y},
		{X: r.Max.X, Y: (r.Min.Y + r.Max.Y) / 2}, {X: r.Max.X, Y: r.Max.Y}, {X: (r.Min.X + r.Max.X) / 2, Y: r.Max.Y},
		{X: r.Min.X, Y: r.Max.Y}, {X: r.Min.X, Y: (r.Min.Y + r.Max.Y) / 2},
	}
}

func fillRect(dst *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(dst.Bounds())
	if r.Empty() {
		return
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		o := dst.PixOffset(r.Min.X, y)
		for x := r.Min.X; x < r.Max.X; x++ {
			dst.Pix[o], dst.Pix[o+1], dst.Pix[o+2], dst.Pix[o+3] = c.R, c.G, c.B, 0xff
			o += 4
		}
	}
}

func blendPixel(dst *image.RGBA, x, y int, c color.RGBA) {
	if !image.Pt(x, y).In(dst.Bounds()) || c.A == 0 {
		return
	}
	o := dst.PixOffset(x, y)
	if c.A == 0xff {
		dst.Pix[o], dst.Pix[o+1], dst.Pix[o+2], dst.Pix[o+3] = c.R, c.G, c.B, 0xff
		return
	}
	a := uint32(c.A)
	ia := 255 - a
	dst.Pix[o] = uint8((uint32(c.R)*a + uint32(dst.Pix[o])*ia) / 255)
	dst.Pix[o+1] = uint8((uint32(c.G)*a + uint32(dst.Pix[o+1])*ia) / 255)
	dst.Pix[o+2] = uint8((uint32(c.B)*a + uint32(dst.Pix[o+2])*ia) / 255)
	dst.Pix[o+3] = uint8(a + uint32(dst.Pix[o+3])*ia/255)
}

func drawLine(dst *image.RGBA, a, b image.Point, t int, c color.RGBA) {
	drawOpaqueLine(dst, a, b, t, color.RGBA{c.R, c.G, c.B, 0xff})
}

func drawOpaqueLine(dst *image.RGBA, a, b image.Point, t int, c color.RGBA) {
	dx := abs(b.X - a.X)
	dy := -abs(b.Y - a.Y)
	sx, sy := 1, 1
	if a.X > b.X {
		sx = -1
	}
	if a.Y > b.Y {
		sy = -1
	}
	err := dx + dy
	x, y := a.X, a.Y
	for {
		if t <= 1 {
			blendPixel(dst, x, y, c)
		} else {
			for yy := y - t/2; yy <= y+t/2; yy++ {
				for xx := x - t/2; xx <= x+t/2; xx++ {
					blendPixel(dst, xx, yy, c)
				}
			}
		}
		if x == b.X && y == b.Y {
			break
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x += sx
		}
		if e2 <= dx {
			err += dx
			y += sy
		}
	}
}

func drawRectOutline(dst *image.RGBA, r image.Rectangle, t int, c color.RGBA) {
	if r.Empty() || t <= 0 {
		return
	}
	if r.Dx() <= 2*t || r.Dy() <= 2*t {
		fillRect(dst, r, c)
		return
	}
	fillRect(dst, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+t), c)
	fillRect(dst, image.Rect(r.Min.X, r.Max.Y-t, r.Max.X, r.Max.Y), c)
	fillRect(dst, image.Rect(r.Min.X, r.Min.Y+t, r.Min.X+t, r.Max.Y-t), c)
	fillRect(dst, image.Rect(r.Max.X-t, r.Min.Y+t, r.Max.X, r.Max.Y-t), c)
}

func drawEllipse(dst *image.RGBA, r image.Rectangle, t int, c color.RGBA) {
	if r.Dx() < 2 || r.Dy() < 2 {
		return
	}
	cx := float64(r.Min.X+r.Max.X) / 2
	cy := float64(r.Min.Y+r.Max.Y) / 2
	rx := float64(r.Dx()) / 2
	ry := float64(r.Dy()) / 2
	steps := int((rx + ry) * 3)
	if steps < 32 {
		steps = 32
	}
	var prev image.Point
	for i := 0; i <= steps; i++ {
		a := 2 * math.Pi * float64(i) / float64(steps)
		p := image.Pt(int(cx+rx*math.Cos(a)), int(cy+ry*math.Sin(a)))
		if i > 0 {
			drawLine(dst, prev, p, t, c)
		}
		prev = p
	}
}

func drawCircleRing(dst *image.RGBA, cx, cy, radius, t int, c color.RGBA) {
	steps := radius * 8
	if steps < 48 {
		steps = 48
	}
	var prev image.Point
	for i := 0; i <= steps; i++ {
		a := 2 * math.Pi * float64(i) / float64(steps)
		p := image.Pt(cx+int(float64(radius)*math.Cos(a)), cy+int(float64(radius)*math.Sin(a)))
		if i > 0 {
			drawLine(dst, prev, p, t, c)
		}
		prev = p
	}
}

func drawCircleAA(dst *image.RGBA, cx, cy, r int, fill, ring color.RGBA, ringW int) {
	mask := cachedCircleMask(r, ringW)
	for y := 0; y < mask.diameter; y++ {
		for x := 0; x < mask.diameter; x++ {
			i := y*mask.diameter + x
			if a := mask.fill[i]; a > 0 {
				c := fill
				c.A = uint8(uint32(a) * uint32(fill.A) / 255)
				blendPixel(dst, cx+x-r-1, cy+y-r-1, c)
			}
			if a := mask.ring[i]; a > 0 {
				c := ring
				c.A = uint8(uint32(a) * uint32(ring.A) / 255)
				blendPixel(dst, cx+x-r-1, cy+y-r-1, c)
			}
		}
	}
}
func fillCircleAA(dst *image.RGBA, cx, cy, r int, c color.RGBA) {
	drawCircleAA(dst, cx, cy, r, c, color.RGBA{}, 0)
}

func fillRoundRect(dst *image.RGBA, r image.Rectangle, radius int, c color.RGBA) {
	f := float64(radius)
	visible := r.Intersect(dst.Bounds())
	for y := visible.Min.Y; y < visible.Max.Y; y++ {
		for x := visible.Min.X; x < visible.Max.X; x++ {
			dx, dy := 0.0, 0.0
			switch {
			case x < r.Min.X+radius && y < r.Min.Y+radius:
				dx, dy = float64(x-(r.Min.X+radius)), float64(y-(r.Min.Y+radius))
			case x >= r.Max.X-radius && y < r.Min.Y+radius:
				dx, dy = float64(x-(r.Max.X-radius-1)), float64(y-(r.Min.Y+radius))
			case x < r.Min.X+radius && y >= r.Max.Y-radius:
				dx, dy = float64(x-(r.Min.X+radius)), float64(y-(r.Max.Y-radius-1))
			case x >= r.Max.X-radius && y >= r.Max.Y-radius:
				dx, dy = float64(x-(r.Max.X-radius-1)), float64(y-(r.Max.Y-radius-1))
			}
			if dx*dx+dy*dy <= f*f {
				blendPixel(dst, x, y, c)
			}
		}
	}
}

func drawRoundRectOutline(dst *image.RGBA, r image.Rectangle, radius int, c color.RGBA) {
	if radius < 1 {
		drawRectOutline(dst, r, 1, c)
		return
	}
	if radius*2 > r.Dx() {
		radius = r.Dx() / 2
	}
	if radius*2 > r.Dy() {
		radius = r.Dy() / 2
	}
	x0, y0 := r.Min.X+radius, r.Min.Y+radius
	x1, y1 := r.Max.X-radius-1, r.Max.Y-radius-1
	fillRect(dst, image.Rect(x0, r.Min.Y, x1+1, r.Min.Y+1), c)
	fillRect(dst, image.Rect(x0, r.Max.Y-1, x1+1, r.Max.Y), c)
	fillRect(dst, image.Rect(r.Min.X, y0, r.Min.X+1, y1+1), c)
	fillRect(dst, image.Rect(r.Max.X-1, y0, r.Max.X, y1+1), c)
	arc(dst, x0, y0, radius, 1, c, math.Pi, 1.5*math.Pi)
	arc(dst, x1, y0, radius, 1, c, 1.5*math.Pi, 2*math.Pi)
	arc(dst, x0, y1, radius, 1, c, 0.5*math.Pi, math.Pi)
	arc(dst, x1, y1, radius, 1, c, 0, 0.5*math.Pi)
}

func normRect(a, b image.Point) image.Rectangle {
	if a.X > b.X {
		a.X, b.X = b.X, a.X
	}
	if a.Y > b.Y {
		a.Y, b.Y = b.Y, a.Y
	}
	return image.Rect(a.X, a.Y, b.X, b.Y)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func min32(a, b uint32) uint32 {
	if a < b {
		return a
	}
	return b
}

func sameColor(a, b color.RGBA) bool {
	return a.R == b.R && a.G == b.G && a.B == b.B
}

func drawText(dst *image.RGBA, s string, pos image.Point, c color.RGBA, size int, family ...string) {
	if s == "" {
		return
	}
	if size <= 0 {
		size = 24
	}
	d := font.Drawer{Dst: dst, Src: image.NewUniform(c), Face: faceFor(size, family...), Dot: fixed.P(pos.X, pos.Y)}
	d.DrawString(s)
}

var faceMu sync.Mutex

type fontFamily struct {
	name, path string
}

var fontFamilies = []fontFamily{
	{"DejaVu Sans", "/usr/share/fonts/dejavu-sans-fonts/DejaVuSans.ttf"},
	{"DejaVu Serif", "/usr/share/fonts/dejavu-serif-fonts/DejaVuSerif.ttf"},
	{"DejaVu Sans Mono", "/usr/share/fonts/dejavu-sans-mono-fonts/DejaVuSansMono.ttf"},
	{"Liberation Sans", "/usr/share/fonts/liberation-sans-fonts/LiberationSans-Regular.ttf"},
}

var (
	uiFontsOnce sync.Once
	uiFontsList []fontFamily
	uiFontPaths map[string]string
)

func uiFonts() []fontFamily {
	uiFontsOnce.Do(func() {
		uiFontsList, uiFontPaths = systemFonts()
		if len(uiFontsList) == 0 {
			for _, ff := range fontFamilies {
				if _, err := os.Stat(ff.path); err == nil {
					uiFontsList = append(uiFontsList, ff)
				}
			}
			if len(uiFontsList) == 0 {
				uiFontsList = []fontFamily{{"DejaVu Sans", ""}}
			}
			uiFontPaths = map[string]string{}
			for _, ff := range uiFontsList {
				uiFontPaths[ff.name] = ff.path
			}
		}
	})
	return uiFontsList
}

func systemFonts() ([]fontFamily, map[string]string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "fc-list", ":charset=41", "--format", "%{file}\t%{family[0]}\t%{style[0]}\n").Output()
	if err != nil {
		return nil, nil
	}
	paths := map[string]string{}
	ranks := map[string]int{}
	for _, line := range strings.Split(string(out), "\n") {
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) < 2 {
			continue
		}
		path := strings.TrimSpace(parts[0])
		name := strings.TrimSpace(parts[1])
		style := ""
		if len(parts) > 2 {
			style = strings.TrimSpace(parts[2])
		}
		if path == "" || name == "" {
			continue
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".ttf" && ext != ".otf" {
			continue
		}
		if _, err := os.Stat(path); err != nil {
			continue
		}
		if _, ok := paths[name]; ok && fontRank(path, style) >= ranks[name] {
			continue
		}
		paths[name] = path
		ranks[name] = fontRank(path, style)
	}
	list := make([]fontFamily, 0, len(paths))
	for name, path := range paths {
		list = append(list, fontFamily{name, path})
	}
	sort.Slice(list, func(i, j int) bool {
		return strings.ToLower(list[i].name) < strings.ToLower(list[j].name)
	})
	return list, paths
}

func fontRank(path, style string) int {
	s := strings.ToLower(style)
	switch {
	case strings.Contains(s, "regular"), strings.Contains(s, "book"),
		strings.Contains(s, "normal"), strings.Contains(s, "roman"),
		strings.Contains(s, "medium"):
		return 0
	case strings.Contains(s, "bold"), strings.Contains(s, "italic"),
		strings.Contains(s, "oblique"):
		return 2
	}
	p := strings.ToLower(path)
	switch {
	case strings.Contains(p, "regular"):
		return 0
	case strings.Contains(p, "bold") || strings.Contains(p, "italic") || strings.Contains(p, "oblique"):
		return 2
	default:
		return 1
	}
}

type faceKey struct {
	size int
	name string
}

var faceCache2 = map[faceKey]font.Face{}
var parsedFonts = map[string]*opentype.Font{}
var fallbackFontOnce sync.Once
var fallbackFont *opentype.Font

func faceFor(size int, family ...string) font.Face {
	name := "DejaVu Sans"
	if len(family) > 0 && family[0] != "" {
		name = family[0]
	}
	k := faceKey{size, name}
	faceMu.Lock()
	if f, ok := faceCache2[k]; ok {
		faceMu.Unlock()
		return f
	}
	faceMu.Unlock()
	path := ""
	uiFonts()
	if p, ok := uiFontPaths[name]; ok {
		path = p
	}
	if path == "" {
		for _, ff := range fontFamilies {
			if ff.name == name {
				path = ff.path
				break
			}
		}
	}
	var f font.Face = basicfont.Face7x13
	if path != "" {
		faceMu.Lock()
		parsed := parsedFonts[path]
		faceMu.Unlock()
		if parsed == nil {
			if b, err := os.ReadFile(path); err == nil {
				if p, err := opentype.Parse(b); err == nil && p != nil {
					parsed = p
					faceMu.Lock()
					if len(parsedFonts) >= 32 {
						clear(parsedFonts)
					}
					parsedFonts[path] = parsed
					faceMu.Unlock()
				}
			}
		}
		if parsed != nil {
			if nf, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingFull}); err == nil {
				f = nf
			}
		}
	}
	if f == basicfont.Face7x13 {
		fallbackFontOnce.Do(func() { fallbackFont, _ = opentype.Parse(goregular.TTF) })
		if fallbackFont != nil {
			if scaled, err := opentype.NewFace(fallbackFont, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingFull}); err == nil {
				f = scaled
			}
		}
	}
	faceMu.Lock()
	if len(faceCache2) >= 256 {
		clear(faceCache2)
	}
	faceCache2[k] = f
	faceMu.Unlock()
	return f
}
func textWidthSize(s string, size int) int {
	return font.MeasureString(faceFor(size), s).Round()
}

func textWidthFont(s string, size int, family string) int {
	if size <= 0 {
		size = 20
	}
	return font.MeasureString(faceFor(size, family), s).Round()
}

func (e *wlEditor) textBounds(a *anno) image.Rectangle {
	sz := a.size
	if sz <= 0 {
		sz = 20
	}
	family := a.font
	if family == "" {
		family = e.font
	}
	size := max(1, int(math.Round(float64(sz)*e.annoScale(a))))
	w := textWidthFont(a.text, size, family)
	if w < e.dp(2) {
		w = e.dp(2)
	}
	pad := e.dp(3)
	return image.Rect(
		a.start.X-pad, a.start.Y-size-pad,
		a.start.X+w+pad, a.start.Y+e.dp(6)+pad,
	)
}

func (e *wlEditor) textIndexAt(p image.Point) int {
	for i := len(e.annos) - 1; i >= 0; i-- {
		if e.annos[i].tool == ToolText && p.In(e.textBounds(&e.annos[i])) {
			return i
		}
	}
	return -1
}

func (e *wlEditor) textCaretAtX(x int, a *anno) int {
	sz := a.size
	if sz <= 0 {
		sz = 20
	}
	size := max(1, int(math.Round(float64(sz)*e.annoScale(a))))
	family := a.font
	if family == "" {
		family = e.font
	}
	runes := []rune(a.text)
	best, bestDist := 0, abs(x-a.start.X)
	for i := 1; i <= len(runes); i++ {
		w := textWidthFont(string(runes[:i]), size, family)
		d := abs(x - (a.start.X + w))
		if d < bestDist {
			best, bestDist = i, d
		}
	}
	return best
}

type keyDef struct{ normal, shift rune }

var layoutUS = map[uint32]keyDef{
	2: {'1', '!'}, 3: {'2', '@'}, 4: {'3', '#'}, 5: {'4', '$'}, 6: {'5', '%'},
	7: {'6', '^'}, 8: {'7', '&'}, 9: {'8', '*'}, 10: {'9', '('}, 11: {'0', ')'},
	12: {'-', '_'}, 13: {'=', '+'}, 16: {'q', 'Q'}, 17: {'w', 'W'}, 18: {'e', 'E'},
	19: {'r', 'R'}, 20: {'t', 'T'}, 21: {'y', 'Y'}, 22: {'u', 'U'}, 23: {'i', 'I'},
	24: {'o', 'O'}, 25: {'p', 'P'}, 26: {'[', '{'}, 27: {']', '}'}, 30: {'a', 'A'},
	31: {'s', 'S'}, 32: {'d', 'D'}, 33: {'f', 'F'}, 34: {'g', 'G'}, 35: {'h', 'H'},
	36: {'j', 'J'}, 37: {'k', 'K'}, 38: {'l', 'L'}, 39: {';', ':'}, 40: {'\'', '"'},
	41: {'`', '~'}, 43: {'\\', '|'}, 44: {'z', 'Z'}, 45: {'x', 'X'}, 46: {'c', 'C'},
	47: {'v', 'V'}, 48: {'b', 'B'}, 49: {'n', 'N'}, 50: {'m', 'M'}, 51: {',', '<'},
	52: {'.', '>'}, 53: {'/', '?'}, 57: {' ', ' '},
}

var layoutRU = map[uint32]keyDef{
	2: {'1', '!'}, 3: {'2', '"'}, 4: {'3', '№'}, 5: {'4', ';'}, 6: {'5', '%'},
	7: {'6', ':'}, 8: {'7', '?'}, 9: {'8', '*'}, 10: {'9', '('}, 11: {'0', ')'},
	12: {'-', '_'}, 13: {'=', '+'}, 16: {'й', 'Й'}, 17: {'ц', 'Ц'}, 18: {'у', 'У'},
	19: {'к', 'К'}, 20: {'е', 'Е'}, 21: {'н', 'Н'}, 22: {'г', 'Г'}, 23: {'ш', 'Ш'},
	24: {'щ', 'Щ'}, 25: {'з', 'З'}, 26: {'х', 'Х'}, 27: {'ъ', 'Ъ'}, 30: {'ф', 'Ф'},
	31: {'ы', 'Ы'}, 32: {'в', 'В'}, 33: {'а', 'А'}, 34: {'п', 'П'}, 35: {'р', 'Р'},
	36: {'о', 'О'}, 37: {'л', 'Л'}, 38: {'д', 'Д'}, 39: {'ж', 'Ж'}, 40: {'э', 'Э'},
	41: {'ё', 'Ё'}, 43: {'\\', '/'}, 44: {'я', 'Я'}, 45: {'ч', 'Ч'}, 46: {'с', 'С'},
	47: {'м', 'М'}, 48: {'и', 'И'}, 49: {'т', 'Т'}, 50: {'ь', 'Ь'}, 51: {'б', 'Б'},
	52: {'ю', 'Ю'}, 53: {'.', ','}, 57: {' ', ' '},
}

func cropOrScale(src image.Image, w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	sb := src.Bounds()
	if sb.Dx() == w && sb.Dy() == h {
		draw.Draw(dst, dst.Bounds(), src, sb.Min, draw.Src)
		return dst
	}

	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, sb, draw.Src, nil)
	return dst
}

func cloneRGBA(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Src)
	return dst
}

func pixelateRGBA(src *image.RGBA, block int) *image.RGBA {
	dst := cloneRGBA(src)
	if block < 2 {
		block = 2
	}
	b := dst.Bounds()
	for by := b.Min.Y; by < b.Max.Y; by += block {
		for bx := b.Min.X; bx < b.Max.X; bx += block {
			var r, g, bl, n uint32
			for y := by; y < by+block && y < b.Max.Y; y++ {
				for x := bx; x < bx+block && x < b.Max.X; x++ {
					o := dst.PixOffset(x, y)
					r += uint32(dst.Pix[o])
					g += uint32(dst.Pix[o+1])
					bl += uint32(dst.Pix[o+2])
					n++
				}
			}
			if n == 0 {
				continue
			}
			r, g, bl = r/n, g/n, bl/n
			for y := by; y < by+block && y < b.Max.Y; y++ {
				for x := bx; x < bx+block && x < b.Max.X; x++ {
					o := dst.PixOffset(x, y)
					dst.Pix[o], dst.Pix[o+1], dst.Pix[o+2] = byte(r), byte(g), byte(bl)
				}
			}
		}
	}
	return dst
}

func copyXRGBRect(dst []byte, src *image.RGBA, r image.Rectangle) {
	r = r.Intersect(src.Rect)
	o := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		i := src.PixOffset(r.Min.X, y)
		for x := r.Min.X; x < r.Max.X; x++ {
			dst[o] = src.Pix[i+2]
			dst[o+1] = src.Pix[i+1]
			dst[o+2] = src.Pix[i]
			dst[o+3] = 0
			i += 4
			o += 4
		}
	}
}

func dashLine(dst *image.RGBA, a, b image.Point, t int, c color.RGBA) {
	const dash = 5
	dx := float64(b.X - a.X)
	dy := float64(b.Y - a.Y)
	ln := math.Hypot(dx, dy)
	if ln < 1 {
		return
	}
	steps := int(ln)
	for i := 0; i < steps; i += dash * 2 {
		j := i + dash
		if j > steps {
			j = steps
		}
		p0 := image.Pt(a.X+int(dx*float64(i)/ln), a.Y+int(dy*float64(i)/ln))
		p1 := image.Pt(a.X+int(dx*float64(j)/ln), a.Y+int(dy*float64(j)/ln))
		drawLine(dst, p0, p1, t, c)
	}
}

func (e *wlEditor) numberSizeOrDefault() int {
	if e.numberSize < 10 {
		return 20
	}
	if e.numberSize > 96 {
		return 96
	}
	return e.numberSize
}

func drawNumber(dst *image.RGBA, n int, center image.Point, c color.RGBA, size int) {
	if size < 1 {
		size = 13
	}
	s := fmt.Sprintf("%d", n)
	w := textWidthSize(s, size)
	drawText(dst, s, image.Pt(center.X-w/2, center.Y+size/3), c, size)
}

func (e *wlEditor) applyCaptureWarning(ctx context.Context) {
	if warning, _ := ctx.Value(captureWarningKey{}).(string); warning != "" {
		if e.captureWarning == "" {
			e.captureWarning = warning
		} else if !strings.Contains(e.captureWarning, warning) {
			e.captureWarning += "\n" + warning
		}
	}
}

func (e *wlEditor) restoreScreenState(s *editScreen) error {
	top := s.toplevel
	if err := sendString(e.display.Context(), top.ID(), 2, "goshot"); err != nil {
		return err
	}
	if err := sendString(e.display.Context(), top.ID(), 3, "goshot"); err != nil {
		return err
	}
	if e.windowSize.X > 0 {
		if err := top.SetMaxSize(int32(s.logical.X), int32(s.logical.Y)); err != nil {
			return err
		}
		if err := top.SetMinSize(int32(min(320, s.logical.X)), int32(min(240, s.logical.Y))); err != nil {
			return err
		}
	}
	if e.windowSize.X == 0 || e.windowFullscreen {
		return top.SetFullscreen(s.output)
	}
	return nil
}
func (e *wlEditor) watchContext(ctx context.Context) func() {
	stop, exited := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(exited)
		select {
		case <-ctx.Done():
			_ = e.display.Context().Close()
		case <-stop:
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { close(stop); <-exited }) }
}
