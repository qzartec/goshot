package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
)

type toolMenuLayout struct {
	panel     image.Rectangle
	body      image.Rectangle
	scrollMax int
	title     image.Point
	icon      image.Point
	close     image.Rectangle

	colorLabel image.Point
	colorValue image.Point
	colors     []image.Rectangle
	colorVals  []color.RGBA
	pick       image.Rectangle

	sizeLabel image.Point
	sizeValue image.Point
	sizeMinus image.Rectangle
	sizePlus  image.Rectangle
	sizeTrack image.Rectangle
	sizeKnob  image.Rectangle

	fontLabel image.Point
	fontField image.Rectangle

	fsLabel image.Point
	fsValue image.Point
	fsMinus image.Rectangle
	fsPlus  image.Rectangle
	fsTrack image.Rectangle
	fsKnob  image.Rectangle

	isText      bool
	isCircle    bool
	hasSize     bool
	hasFontSize bool
}

func toolHasMenu(t Tool) bool {
	switch t {
	case ToolPencil, ToolLine, ToolArrow, ToolRect,
		ToolEllipse, ToolMarker, ToolText, ToolCircleCount:
		return true
	}
	return false
}

func toolName(t Tool) string {
	switch t {
	case ToolSelect:
		return "Selection"
	case ToolPencil:
		return "Pencil"
	case ToolLine:
		return "Line"
	case ToolArrow:
		return "Arrow"
	case ToolRect:
		return "Rectangle"
	case ToolEllipse:
		return "Ellipse"
	case ToolMarker:
		return "Marker"
	case ToolText:
		return "Text"
	case ToolPixelate:
		return "Pixelate"
	case ToolInvert:
		return "Invert"
	case ToolCircleCount:
		return "Circle Counter"
	case ToolMove:
		return "Move"
	}
	return ""
}

func toolIcon(t Tool) iconKind {
	switch t {
	case ToolPencil:
		return icoPencil
	case ToolLine:
		return icoLine
	case ToolArrow:
		return icoArrow
	case ToolSelect:
		return icoSelection
	case ToolRect:
		return icoRect
	case ToolEllipse:
		return icoEllipse
	case ToolMarker:
		return icoMarker
	case ToolText:
		return icoText
	case ToolPixelate:
		return icoPixelate
	case ToolInvert:
		return icoInvert
	case ToolCircleCount:
		return icoCircleCount
	case ToolMove:
		return icoMove
	}
	return icoPencil
}

func (e *wlEditor) buttonAt(p image.Point) (tbButton, bool) {
	rects, _ := e.toolbarVisuals()
	for i, b := range e.buttons {
		if p.In(rects[i].Inset(-e.dp((tbGap+1)/2))) || p.In(b.rect.Inset(-e.dp((tbGap+1)/2))) {
			return b, true
		}
	}
	return tbButton{}, false
}

func rectCenter(r image.Rectangle) (int, int) {
	return (r.Min.X + r.Max.X) / 2, (r.Min.Y + r.Max.Y) / 2
}

func (e *wlEditor) openToolMenu(t Tool, anchor image.Rectangle) {
	if !toolHasMenu(t) {
		return
	}
	e.tool = t
	e.toolMenu = true
	e.toolMenuTool = t
	e.toolMenuAnchor = anchor
	e.toolMenuScroll = 0
	e.toolMenuHover = 0
	e.toolMenuHoverIdx = -1
	e.toolMenuDrag = 0
	e.fontOpen = false
	e.hover = -1
	e.barDirty = true
	e.compose(true)
	e.flush()
}

func (e *wlEditor) closeToolMenu() {
	e.toolMenu = false
	e.toolMenuHover = 0
	e.toolMenuHoverIdx = -1
	e.toolMenuDrag = 0
	e.fontOpen = false
	e.hover = -1
	e.barDirty = true
	e.persistSettings(true)
}

func sliderRects(e *wlEditor, panel image.Rectangle, pad, cy, minV, maxV, cur int) (minus, plus, track, knob image.Rectangle) {
	btn := e.dp(24)
	minus = image.Rect(panel.Min.X+pad, cy-btn/2, panel.Min.X+pad+btn, cy+btn/2)
	plus = image.Rect(panel.Max.X-pad-btn, cy-btn/2, panel.Max.X-pad, cy+btn/2)
	x0 := minus.Max.X + e.dp(10)
	x1 := plus.Min.X - e.dp(10)
	if x1 <= x0 {
		x1 = x0 + 1
	}
	track = image.Rect(x0, cy-e.dp(12), x1, cy+e.dp(12))
	frac := 0.0
	if maxV > minV {
		frac = float64(cur-minV) / float64(maxV-minV)
	}
	frac = math.Max(0, math.Min(1, frac))
	kx := x0 + int(math.Round(frac*float64(x1-x0)))
	knob = image.Rect(kx-e.dp(7), cy-e.dp(7), kx+e.dp(7), cy+e.dp(7))
	return
}

func sliderValue(x int, track image.Rectangle, minV, maxV int) int {
	if track.Dx() <= 0 || maxV <= minV {
		return minV
	}
	frac := float64(x-track.Min.X) / float64(track.Dx())
	frac = math.Max(0, math.Min(1, frac))
	return minV + int(math.Round(frac*float64(maxV-minV)))
}

func (e *wlEditor) toolMenuLayout() toolMenuLayout {
	pad := e.dp(14)
	panelW := e.dp(320)
	if max := e.w - 2*pad; panelW > max {
		panelW = max
	}
	panelW = max(1, panelW)
	headerH := e.dp(42)
	gap := e.dp(8)
	cell := e.dp(36)

	vals := e.paletteColors()
	if e.hasCustom {
		vals = append(vals, e.customCol)
	}
	pickable := true
	n := len(vals)
	if pickable {
		n++
	}
	perRow := (panelW - 2*pad) / cell
	if perRow < 1 {
		perRow = 1
	}
	if perRow > 5 {
		perRow = 5
	}
	rows := (n + perRow - 1) / perRow

	isText := e.toolMenuTool == ToolText
	isCircle := e.toolMenuTool == ToolCircleCount
	hasSize := !isText
	hasFontSize := isText || isCircle

	panelH := pad + headerH + gap + e.dp(18) + rows*cell
	if isText {
		panelH += e.dp(12) + e.dp(18) + e.dp(40)
	}
	if hasSize {
		panelH += e.dp(12) + e.dp(18) + e.dp(34)
	}
	if hasFontSize {
		if isText {
			panelH += e.dp(10)
		} else {
			panelH += e.dp(12)
		}
		panelH += e.dp(18) + e.dp(34)
	}
	panelH += pad

	contentH := panelH
	panelH = max(1, min(panelH, e.h-2*pad))
	a := e.toolMenuAnchor
	x := a.Min.X + a.Dx()/2 - panelW/2
	y := a.Min.Y - e.dp(10) - panelH
	if y < pad {
		y = a.Max.Y + e.dp(10)
	}
	if x < pad {
		x = pad
	}
	if x+panelW > e.w-pad {
		x = e.w - pad - panelW
	}
	if y+panelH > e.h-pad {
		y = e.h - pad - panelH
	}
	if y < pad {
		y = pad
	}
	panel := image.Rect(x, y, x+panelW, y+panelH)

	L := toolMenuLayout{
		panel:       panel,
		title:       image.Pt(panel.Min.X+pad+e.dp(30), panel.Min.Y+pad+e.dp(19)),
		icon:        image.Pt(panel.Min.X+pad+e.dp(11), panel.Min.Y+pad+e.dp(19)),
		close:       image.Rect(panel.Max.X-pad-e.dp(24), panel.Min.Y+pad+e.dp(5), panel.Max.X-pad, panel.Min.Y+pad+e.dp(29)),
		isText:      isText,
		isCircle:    isCircle,
		hasSize:     hasSize,
		hasFontSize: hasFontSize,
	}
	y = panel.Min.Y + pad + headerH + gap

	L.colorLabel = image.Pt(panel.Min.X+pad, y+e.dp(13))
	cv := colorLabel(e.col)
	L.colorValue = image.Pt(panel.Max.X-pad-textWidthSize(cv, e.dp(11)), y+e.dp(13))
	y += e.dp(18)
	for i, v := range vals {
		row, col := i/perRow, i%perRow
		inRow := perRow
		if row == rows-1 {
			inRow = n - row*perRow
		}
		startX := panel.Min.X + (panelW-inRow*cell)/2
		cx := startX + col*cell + cell/2
		cy := y + row*cell + cell/2
		L.colors = append(L.colors, image.Rect(cx-cell/2, cy-cell/2, cx+cell/2, cy+cell/2))
		L.colorVals = append(L.colorVals, v)
	}
	if pickable {
		i := len(vals)
		row, col := i/perRow, i%perRow
		inRow := perRow
		if row == rows-1 {
			inRow = n - row*perRow
		}
		startX := panel.Min.X + (panelW-inRow*cell)/2
		cx := startX + col*cell + cell/2
		cy := y + row*cell + cell/2
		L.pick = image.Rect(cx-cell/2, cy-cell/2, cx+cell/2, cy+cell/2)
	}
	y += rows * cell

	if isText {
		y += e.dp(12)
		L.fontLabel = image.Pt(panel.Min.X+pad, y+e.dp(13))
		y += e.dp(18)
		L.fontField = image.Rect(panel.Min.X+pad, y, panel.Max.X-pad, y+e.dp(40))
		y += e.dp(40)
	}

	if hasSize {
		y += e.dp(12)
		L.sizeLabel = image.Pt(panel.Min.X+pad, y+e.dp(13))
		sv := fmt.Sprintf("%d px", e.thick)
		L.sizeValue = image.Pt(panel.Max.X-pad-textWidthSize(sv, e.dp(11)), y+e.dp(13))
		y += e.dp(18)
		L.sizeMinus, L.sizePlus, L.sizeTrack, L.sizeKnob = sliderRects(e, panel, pad, y+e.dp(17), 2, 12, e.thick)
		y += e.dp(34)
	}

	if hasFontSize {
		if isText {
			y += e.dp(10)
		} else {
			y += e.dp(12)
		}
		fsCur := e.textSizeOrDefault()
		fsMax := 64
		if isCircle {
			fsCur = e.numberSizeOrDefault()
			fsMax = 96
		}
		L.fsLabel = image.Pt(panel.Min.X+pad, y+e.dp(13))
		fv := fmt.Sprintf("%d px", fsCur)
		L.fsValue = image.Pt(panel.Max.X-pad-textWidthSize(fv, e.dp(11)), y+e.dp(13))
		y += e.dp(18)
		L.fsMinus, L.fsPlus, L.fsTrack, L.fsKnob = sliderRects(e, panel, pad, y+e.dp(17), 10, fsMax, fsCur)
	}
	L.body = image.Rect(panel.Min.X, panel.Min.Y+pad+headerH+gap, panel.Max.X, panel.Max.Y-pad)
	L.scrollMax = max(0, contentH-panelH)
	e.toolMenuScroll = clampInt(e.toolMenuScroll, 0, L.scrollMax)
	shift := image.Pt(0, -e.toolMenuScroll)
	for _, p := range []*image.Point{&L.colorLabel, &L.colorValue, &L.sizeLabel, &L.sizeValue, &L.fontLabel, &L.fsLabel, &L.fsValue} {
		*p = p.Add(shift)
	}
	for i := range L.colors {
		L.colors[i] = L.colors[i].Add(shift)
	}
	for _, r := range []*image.Rectangle{&L.pick, &L.sizeMinus, &L.sizePlus, &L.sizeTrack, &L.sizeKnob, &L.fontField, &L.fsMinus, &L.fsPlus, &L.fsTrack, &L.fsKnob} {
		if !r.Empty() {
			*r = r.Add(shift)
		}
	}
	return L
}

func (e *wlEditor) toolMenuHit(p image.Point) (int, int) {
	if !e.toolMenu {
		return 0, -1
	}
	L := e.toolMenuLayout()
	if !p.In(L.panel) {
		return 0, -1
	}
	if p.In(L.close) {
		return 10, 0
	}
	if !p.In(L.body) {
		return 0, -1
	}
	for i, r := range L.colors {
		if p.In(r) {
			return 1, i
		}
	}
	if !L.pick.Empty() && p.In(L.pick) {
		return 4, 0
	}
	if L.isText && p.In(L.fontField) {
		return 12, 0
	}
	if L.hasSize {
		switch {
		case p.In(L.sizeMinus):
			return 6, 0
		case p.In(L.sizePlus):
			return 7, 0
		case p.In(L.sizeTrack):
			return 2, 0
		}
	}
	if L.hasFontSize {
		switch {
		case p.In(L.fsMinus):
			return 8, 0
		case p.In(L.fsPlus):
			return 9, 0
		case p.In(L.fsTrack):
			return 5, 0
		}
	}
	return 0, -1
}

func (e *wlEditor) fontDropdown() (image.Rectangle, int, int) {
	fonts := uiFonts()
	L := e.toolMenuLayout()
	if len(fonts) == 0 || L.fontField.Empty() {
		return image.Rectangle{}, 0, 0
	}
	rows := 9
	if len(fonts) < rows {
		rows = len(fonts)
	}
	rowH := e.dp(32)
	padY := e.dp(6)
	h := rows*rowH + 2*padY
	x := L.panel.Min.X
	y := L.fontField.Max.Y + e.dp(6)
	if y+h > e.h-e.dp(8) {
		y = L.fontField.Min.Y - e.dp(6) - h
	}
	if y < e.dp(8) {
		y = e.dp(8)
	}
	if y+h > e.h-e.dp(8) {
		h = e.h - e.dp(8) - y
	}
	rows = min(rows, max(0, (h-2*padY)/rowH))
	h = rows*rowH + 2*padY
	rect := image.Rect(x, y, x+L.panel.Dx(), y+h)
	first := e.fontScroll
	if first < 0 {
		first = 0
	}
	if max := len(fonts) - rows; first > max {
		first = max
	}
	if first < 0 {
		first = 0
	}
	e.fontScroll = first
	return rect, first, rows
}

func (e *wlEditor) fontRowAt(p image.Point) int {
	if !e.fontOpen {
		return -1
	}
	rect, first, count := e.fontDropdown()
	if rect.Empty() || !p.In(rect) {
		return -1
	}
	row := (p.Y - rect.Min.Y - e.dp(6)) / e.dp(32)
	if row < 0 || row >= count {
		return -1
	}
	return first + row
}

func (e *wlEditor) openFontDropdown() {
	fonts := uiFonts()
	if len(fonts) == 0 {
		return
	}
	e.fontOpen = true
	selected := 0
	wanted := e.font
	if wanted == "" {
		wanted = "DejaVu Sans"
	}
	for i, f := range fonts {
		if f.name == wanted {
			selected = i
			break
		}
	}
	rows := 9
	if len(fonts) < rows {
		rows = len(fonts)
	}
	e.fontScroll = selected - rows/2
	if e.fontScroll < 0 {
		e.fontScroll = 0
	}
	if max := len(fonts) - rows; e.fontScroll > max {
		e.fontScroll = max
	}
	e.toolMenuHover = 0
	e.toolMenuHoverIdx = -1
	e.compose(true)
	e.flush()
}

func (e *wlEditor) applyFontIndex(i int) {
	fonts := uiFonts()
	if i < 0 || i >= len(fonts) {
		return
	}
	e.font = fonts[i].name
	if e.textEditing && e.textAnno != nil {
		e.textAnno.font = e.font
	}
	e.fontOpen = false
	e.persistSettings(true)
	e.compose(true)
	e.flush()
}

func (e *wlEditor) scrollFonts(delta int) {
	fonts := uiFonts()
	rows := 9
	if len(fonts) < rows {
		rows = len(fonts)
	}
	if rows <= 0 {
		return
	}
	e.fontScroll += delta
	if e.fontScroll < 0 {
		e.fontScroll = 0
	}
	if max := len(fonts) - rows; e.fontScroll > max {
		e.fontScroll = max
	}
	e.compose(true)
	e.flush()
}

func (e *wlEditor) textSizeOrDefault() int {
	if e.textSize < 10 {
		return 20
	}
	if e.textSize > 64 {
		return 64
	}
	return e.textSize
}

func (e *wlEditor) toolMenuApply(kind, idx int) {
	L := e.toolMenuLayout()
	switch kind {
	case 1:
		if idx >= 0 && idx < len(L.colorVals) {
			e.col = L.colorVals[idx]
			if e.textEditing && e.textAnno != nil {
				e.textAnno.col = e.col
			}
		}
	case 4:
		e.pickCustomColor()
		if e.textEditing && e.textAnno != nil {
			e.textAnno.col = e.col
		}
	case 6:
		e.thick--
		if e.thick < 2 {
			e.thick = 2
		}
	case 7:
		e.thick++
		if e.thick > 12 {
			e.thick = 12
		}
	case 8:
		if L.isCircle {
			e.numberSize = e.numberSizeOrDefault() - 2
			if e.numberSize < 10 {
				e.numberSize = 10
			}
		} else {
			e.textSize = e.textSizeOrDefault() - 2
			if e.textSize < 10 {
				e.textSize = 10
			}
			if e.textEditing && e.textAnno != nil {
				e.textAnno.size = e.textSize
			}
		}
	case 9:
		if L.isCircle {
			e.numberSize = e.numberSizeOrDefault() + 2
			if e.numberSize > 96 {
				e.numberSize = 96
			}
		} else {
			e.textSize = e.textSizeOrDefault() + 2
			if e.textSize > 64 {
				e.textSize = 64
			}
			if e.textEditing && e.textAnno != nil {
				e.textAnno.size = e.textSize
			}
		}
	case 10:
		e.closeToolMenu()
		e.compose(true)
		e.flush()
		return
	case 12:
		e.fontOpen = !e.fontOpen
		if e.fontOpen {
			e.openFontDropdown()
		} else {
			e.compose(true)
			e.flush()
		}
		return
	}
	e.persistSettings(true)
	e.barDirty = true
	e.compose(true)
	e.flush()
}

func (e *wlEditor) toolMenuApplyAt(kind, x int) {
	L := e.toolMenuLayout()
	switch kind {
	case 2:
		e.thick = sliderValue(x, L.sizeTrack, 2, 12)
	case 5:
		if L.isCircle {
			e.numberSize = sliderValue(x, L.fsTrack, 10, 96)
		} else {
			e.textSize = sliderValue(x, L.fsTrack, 10, 64)
			if e.textEditing && e.textAnno != nil {
				e.textAnno.size = e.textSize
			}
		}
	}
	e.persistSettings(false)
	e.barDirty = true
	e.compose(true)
	e.flush()
}

func (e *wlEditor) drawToolMenu(dst *image.RGBA) {
	if !e.toolMenu {
		return
	}
	L := e.toolMenuLayout()
	fillRoundRect(dst, L.panel, e.dp(14), color.RGBA{0x1b, 0x1c, 0x20, 0xff})
	drawRoundRectOutline(dst, L.panel, e.dp(14), color.RGBA{0x3a, 0x3c, 0x42, 0xff})
	drawIcon(dst, toolIcon(e.toolMenuTool), L.icon.X, L.icon.Y, e.dp(22), colWhite)
	drawText(dst, toolName(e.toolMenuTool), L.title, colWhite, e.dp(16))

	cx, cy := rectCenter(L.close)
	if e.toolMenuHover == 10 {
		fillCircleAA(dst, cx, cy, e.dp(11), colHover)
	}
	drawLine(dst, image.Pt(cx-e.dp(4), cy-e.dp(4)), image.Pt(cx+e.dp(4), cy+e.dp(4)), e.dp(2), colorDimText)
	drawLine(dst, image.Pt(cx+e.dp(4), cy-e.dp(4)), image.Pt(cx-e.dp(4), cy+e.dp(4)), e.dp(2), colorDimText)

	sepY := L.panel.Min.Y + e.dp(14) + e.dp(42) + e.dp(4)
	fillRect(dst, image.Rect(L.panel.Min.X+e.dp(14), sepY, L.panel.Max.X-e.dp(14), sepY+e.dp(1)),
		color.RGBA{0x32, 0x34, 0x3a, 0xff})

	fullDst := dst
	dst = dst.SubImage(L.body.Intersect(dst.Bounds())).(*image.RGBA)
	drawText(dst, "COLOR", L.colorLabel, colorDimText, e.dp(10))
	drawText(dst, colorLabel(e.col), L.colorValue, colWhite, e.dp(11))
	for i, r := range L.colors {
		v := L.colorVals[i]
		ccx, ccy := rectCenter(r)
		ring := colBarBor
		rw := e.dp(1)
		if sameColor(v, e.col) || (e.toolMenuHover == 1 && e.toolMenuHoverIdx == i) {
			ring = colWhite
			rw = e.dp(2)
		}
		drawCircleAA(dst, ccx, ccy, e.dp(12), v, ring, rw)
	}
	if !L.pick.Empty() {
		pcx, pcy := rectCenter(L.pick)
		ring := colBarBor
		if e.toolMenuHover == 4 {
			ring = colWhite
		}
		drawCircleAA(dst, pcx, pcy, e.dp(12), colBubble, ring, e.dp(1))
		drawLine(dst, image.Pt(pcx-e.dp(5), pcy), image.Pt(pcx+e.dp(5), pcy), e.dp(2), colWhite)
		drawLine(dst, image.Pt(pcx, pcy-e.dp(5)), image.Pt(pcx, pcy+e.dp(5)), e.dp(2), colWhite)
	}

	if L.isText {
		drawText(dst, "FONT", L.fontLabel, colorDimText, e.dp(10))
		border := color.RGBA{0x3a, 0x3c, 0x42, 0xff}
		if e.fontOpen || e.toolMenuHover == 12 {
			border = colWhite
		}
		fillRoundRect(dst, L.fontField, e.dp(8), color.RGBA{0x26, 0x28, 0x2d, 0xff})
		drawRoundRectOutline(dst, L.fontField, e.dp(8), border)
		name := e.font
		if name == "" {
			name = "DejaVu Sans"
		}
		drawTextInBox(dst, name, image.Rect(L.fontField.Min.X+e.dp(10), L.fontField.Min.Y+e.dp(4), L.fontField.Max.X-e.dp(32), L.fontField.Max.Y-e.dp(4)), colWhite, e.dp(15), name)
		fx := L.fontField.Max.X - e.dp(16)
		fy := (L.fontField.Min.Y + L.fontField.Max.Y) / 2
		drawLine(dst, image.Pt(fx-e.dp(4), fy-e.dp(2)), image.Pt(fx, fy+e.dp(2)), e.dp(2), colorDimText)
		drawLine(dst, image.Pt(fx, fy+e.dp(2)), image.Pt(fx+e.dp(4), fy-e.dp(2)), e.dp(2), colorDimText)
	}

	if L.hasSize {
		drawText(dst, "SIZE", L.sizeLabel, colorDimText, e.dp(10))
		drawText(dst, fmt.Sprintf("%d px", e.thick), L.sizeValue, colWhite, e.dp(11))
		e.drawSlider(dst, L.sizeTrack, L.sizeKnob, L.sizeMinus, L.sizePlus, 2, 6, 7)
	}

	if L.hasFontSize {
		fsCur := e.textSizeOrDefault()
		if L.isCircle {
			fsCur = e.numberSizeOrDefault()
		}
		drawText(dst, "FONT SIZE", L.fsLabel, colorDimText, e.dp(10))
		drawText(dst, fmt.Sprintf("%d px", fsCur), L.fsValue, colWhite, e.dp(11))
		e.drawSlider(dst, L.fsTrack, L.fsKnob, L.fsMinus, L.fsPlus, 5, 8, 9)
	}

	if L.scrollMax > 0 {
		track := image.Rect(L.panel.Max.X-e.dp(6), L.body.Min.Y, L.panel.Max.X-e.dp(3), L.body.Max.Y)
		fillRect(fullDst, track, colBarBor)
		thumbH := max(e.dp(18), track.Dy()*L.body.Dy()/(L.body.Dy()+L.scrollMax))
		y := track.Min.Y + (track.Dy()-thumbH)*e.toolMenuScroll/L.scrollMax
		fillRect(fullDst, image.Rect(track.Min.X, y, track.Max.X, y+thumbH), colAccent)
	}
	if e.fontOpen {
		e.drawFontDropdown(fullDst)
	}
}

func (e *wlEditor) drawFontDropdown(dst *image.RGBA) {
	fonts := uiFonts()
	rect, first, count := e.fontDropdown()
	if rect.Empty() || count == 0 {
		return
	}
	fillRoundRect(dst, rect, e.dp(10), color.RGBA{0x1b, 0x1c, 0x20, 0xff})
	drawRoundRectOutline(dst, rect, e.dp(10), color.RGBA{0x3a, 0x3c, 0x42, 0xff})
	rowH := e.dp(32)
	for i := 0; i < count; i++ {
		idx := first + i
		if idx >= len(fonts) {
			break
		}
		row := image.Rect(
			rect.Min.X+e.dp(4),
			rect.Min.Y+e.dp(6)+i*rowH,
			rect.Max.X-e.dp(4),
			rect.Min.Y+e.dp(6)+(i+1)*rowH,
		)
		selected := fonts[idx].name == e.font ||
			(e.font == "" && fonts[idx].name == "DejaVu Sans")
		hover := e.toolMenuHover == 11 && e.toolMenuHoverIdx == idx
		if selected || hover {
			fillRoundRect(dst, row, e.dp(6), colHover)
		}
		drawTextInBox(dst, fonts[idx].name, row.Inset(e.dp(5)), colWhite, e.dp(15), fonts[idx].name)
	}
	if len(fonts) > count {
		track := image.Rect(rect.Max.X-e.dp(5), rect.Min.Y+e.dp(6), rect.Max.X-e.dp(3), rect.Max.Y-e.dp(6))
		fillRect(dst, track, color.RGBA{0x32, 0x34, 0x3a, 0xff})
		h := track.Dy() * count / len(fonts)
		if h < e.dp(20) {
			h = e.dp(20)
		}
		maxFirst := len(fonts) - count
		y := track.Min.Y
		if maxFirst > 0 {
			y += (track.Dy() - h) * first / maxFirst
		}
		fillRect(dst, image.Rect(track.Min.X, y, track.Max.X, y+h), colAccent)
	}
}

func (e *wlEditor) drawSlider(dst *image.RGBA, track, knob, minus, plus image.Rectangle, kindTrack, kindMinus, kindPlus int) {
	cy := (track.Min.Y + track.Max.Y) / 2
	trackCol := color.RGBA{0x32, 0x34, 0x3a, 0xff}
	fillRoundRect(dst, image.Rect(track.Min.X, cy-e.dp(2), track.Max.X, cy+e.dp(2)), e.dp(2), trackCol)
	kx, _ := rectCenter(knob)
	if kx > track.Min.X {
		fillRoundRect(dst, image.Rect(track.Min.X, cy-e.dp(2), kx, cy+e.dp(2)), e.dp(2), colAccent)
	}
	drawCircleAA(dst, kx, cy, e.dp(8), colWhite, colAccent, e.dp(2))
	if e.toolMenuHover == kindTrack {
		drawCircleRing(dst, kx, cy, e.dp(11), e.dp(1), colWhite)
	}

	for _, b := range []struct {
		r    image.Rectangle
		kind int
		plus bool
	}{
		{minus, kindMinus, false},
		{plus, kindPlus, true},
	} {
		bcx, bcy := rectCenter(b.r)
		fill := colBubble
		if e.toolMenuHover == b.kind {
			fill = colHover
		}
		drawCircleAA(dst, bcx, bcy, e.dp(10), fill, color.RGBA{0x3a, 0x3c, 0x42, 0xff}, e.dp(1))
		drawLine(dst, image.Pt(bcx-e.dp(4), bcy), image.Pt(bcx+e.dp(4), bcy), e.dp(2), colWhite)
		if b.plus {
			drawLine(dst, image.Pt(bcx, bcy-e.dp(4)), image.Pt(bcx, bcy+e.dp(4)), e.dp(2), colWhite)
		}
	}
}

func (e *wlEditor) pickCustomColor() {
	e.closeToolMenu()
	e.pickingColor = true
	e.hover = -1
	e.compose(true)
	e.flush()
}
