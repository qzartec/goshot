package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"
)

func (e *wlEditor) toolbarItems() []tbButton {
	items := []tbButton{
		{kind: 0, tool: ToolPencil, action: actTool, icon: icoPencil},
		{kind: 0, tool: ToolLine, action: actTool, icon: icoLine},
		{kind: 0, tool: ToolArrow, action: actTool, icon: icoArrow},
		{kind: 0, tool: ToolSelect, action: actTool, icon: icoSelection},
		{kind: 0, tool: ToolRect, action: actTool, icon: icoRect},
		{kind: 0, tool: ToolEllipse, action: actTool, icon: icoEllipse},
		{kind: 0, tool: ToolMarker, action: actTool, icon: icoMarker},
		{kind: 0, tool: ToolText, action: actTool, icon: icoText},
		{kind: 0, tool: ToolPixelate, action: actTool, icon: icoPixelate},
		{kind: 0, tool: ToolInvert, action: actTool, icon: icoInvert},
		{kind: 0, tool: ToolCircleCount, action: actTool, icon: icoCircleCount},
		{kind: 1, action: actUndo, icon: icoUndo},
		{kind: 1, action: actRedo, icon: icoRedo},
		{kind: 1, action: actCancel, icon: icoCancel},
		{kind: 1, action: actSave, icon: icoSave},
		{kind: 1, action: actCopy, icon: icoCopy},
		{kind: 1, action: actPin, icon: icoPin},
		{kind: 1, action: actOCR, icon: icoOCR},
		{kind: 1, action: actBarcode, icon: icoBarcode},
		{kind: 1, action: actVideo, icon: icoVideo},
		{kind: 1, action: actSizeInc, icon: icoPlus},
		{kind: 1, action: actSizeDec, icon: icoMinus},
	}
	for i, c := range e.paletteColors() {
		items = append(items, tbButton{kind: 2, action: actColor, col: c, colorIndex: i})
	}
	if e.hasCustom {
		items = append(items, tbButton{kind: 2, action: actColor, col: e.customCol, colorIndex: len(palette)})
	}
	items = append(items, tbButton{kind: 1, action: actColorPick, icon: icoPicker})
	return items
}

const (
	tbD      = 42
	tbGap    = 7
	tbMargin = 12
	tbOffset = 14
)

func toolbarRunCount(items []tbButton, first, capacity int) int {
	n := min(capacity, len(items)-first)
	if n > 0 && first+n < len(items) && items[first+n-1].action == actSizeInc && items[first+n].action == actSizeDec {
		n--
	}
	return n
}

func (e *wlEditor) layoutToolbar() {
	if e.sel.Empty() {
		e.buttons = nil
		return
	}
	if e.windowSize.X > 0 {
		e.layoutLegacyToolbar()
		return
	}
	defer e.placeExitButton()
	var colors, editing, services []tbButton
	for _, button := range e.toolbarItems() {
		switch {
		case button.action == actCancel:
			continue
		case button.kind == 2 || button.action == actColorPick:
			colors = append(colors, button)
		case button.kind == 0 || button.action == actUndo || button.action == actRedo || button.action == actSizeInc || button.action == actSizeDec:
			editing = append(editing, button)
		default:
			services = append(services, button)
		}
	}
	d, gap, margin, offset := e.dp(tbD), e.dp(tbGap), e.dp(tbMargin), e.dp(tbOffset)
	step := d + gap
	e.buttons = e.buttons[:0]
	cx := (e.sel.Min.X + e.sel.Max.X) / 2
	horizontal := func(items []tbButton, top bool) {
		if len(items) == 0 {
			return
		}
		serviceX := toolbarClamp(e.sel.Max.X+offset, margin, max(margin, e.w-margin-d))
		available := max(d, serviceX-gap-margin)
		cols := max(1, (available+gap)/step)
		cols = min(cols, len(items))
		if !top && cols > 1 && len(items)%cols == 1 {
			cols--
		}
		rows := (len(items) + cols - 1) / cols
		width, height := cols*step-gap, rows*step-gap
		x := toolbarClamp(cx-width/2, margin, max(margin, serviceX-gap-width))
		y := e.sel.Max.Y + offset
		if top {
			y = e.sel.Min.Y - offset - height
		}
		y = toolbarClamp(y, margin, max(margin, e.h-margin-height))
		for i, button := range items {
			px, py := x+(i%cols)*step, y+(i/cols)*step
			button.rect = image.Rect(px, py, px+d, py+d)
			e.buttons = append(e.buttons, button)
		}
	}
	horizontal(colors, true)
	horizontal(editing, false)
	rows := max(1, (e.h-2*margin+gap)/step)
	rows = min(rows, len(services))
	cols := (len(services) + rows - 1) / rows
	width, height := cols*step-gap, rows*step-gap
	x := toolbarClamp(e.sel.Max.X+offset, margin, max(margin, e.w-margin-width))
	y := toolbarClamp(e.exitButtonRect().Max.Y+gap, margin, max(margin, e.h-margin-height))
	if image.Rect(x, y, x+width, y+height).Overlaps(e.exitButtonRect().Inset(-gap)) {
		y = min(e.exitButtonRect().Max.Y+gap, max(margin, e.h-margin-height))
	}
	for i, button := range services {
		px, py := x+(i/rows)*step, y+(i%rows)*step
		button.rect = image.Rect(px, py, px+d, py+d)
		e.buttons = append(e.buttons, button)
	}
}

func (e *wlEditor) toolbarVisuals() ([]image.Rectangle, []float64) {
	rects := make([]image.Rectangle, len(e.buttons))
	scales := e.toolbarTargets()
	if e.display != nil && !reducedMotion() && len(e.motionScales) == len(scales) {
		copy(scales, e.motionScales)
	}

	for i, b := range e.buttons {
		cx, cy := rectCenter(b.rect)
		for j, other := range e.buttons {
			if b.action == actCancel || other.action == actCancel || i == j || scales[j] <= 1 {
				continue
			}
			ox, oy := rectCenter(other.rect)
			extra := float64(e.dp(tbD)) * (scales[j] - 1) / 2
			if cy == oy && abs(cx-ox) <= e.dp(tbD+tbGap)*3 {
				if cx < ox {
					cx -= int(math.Round(extra))
				} else {
					cx += int(math.Round(extra))
				}
			} else if cx == ox && abs(cy-oy) <= e.dp(tbD+tbGap)*3 {
				if cy < oy {
					cy -= int(math.Round(extra))
				} else {
					cy += int(math.Round(extra))
				}
			}
		}
		d := int(math.Round(float64(e.dp(tbD)) * scales[i]))
		d = min(d, e.w, e.h)
		x := clampInt(cx-d/2, 0, e.w-d)
		y := clampInt(cy-d/2, 0, e.h-d)
		rects[i] = image.Rect(x, y, x+d, y+d)
	}
	return rects, scales
}

func (e *wlEditor) drawToolbar(dst *image.RGBA) {
	type scaled struct {
		idx int
		s   float64
	}
	rects, scales := e.toolbarVisuals()
	order := make([]scaled, len(e.buttons))
	for i := range e.buttons {
		order[i] = scaled{idx: i, s: scales[i]}
	}
	sort.SliceStable(order, func(a, b int) bool { return order[a].s < order[b].s })

	for _, o := range order {
		i := o.idx
		b := e.buttons[i]
		cx, cy := rectCenter(rects[i])
		s := o.s
		fillCircleAA(dst, cx, cy+e.dp(3), int(math.Round(float64(e.dp(22))*s)), color.RGBA{0, 0, 0, 60})
		fill := colorBubble
		if i == e.hover {
			fill = colHover
		}
		ring := colBarBor
		ringW := int(math.Max(1, math.Round(float64(e.dp(1))*s)))
		active := b.kind == 0 && b.tool == e.tool
		if active {
			fill = color.RGBA{58, 42, 44, 255}
		}
		if active || b.action == actCancel {
			ring = colAccent
			ringW = int(math.Max(1, math.Round(float64(e.dp(2))*s)))
		}
		if b.kind == 2 && sameColor(b.col, e.col) {
			ring = colWhite
			ringW = int(math.Max(1, math.Round(float64(e.dp(2))*s)))
		}
		ocrEnabled := true
		if b.action == actOCR {
			ocrEnabled, _ = e.ocrButtonState()
		}
		var asset *iconAsset
		if b.kind != 2 {
			asset = iconAssets()[b.icon]
		}
		badge := asset != nil && asset.badge
		switch {
		case b.kind == 2:
			drawCircleAA(dst, cx, cy, int(math.Round(float64(e.dp(19))*s)), fill, ring, ringW)
			fillCircleAA(dst, cx, cy, int(math.Round(float64(e.dp(11))*s)), b.col)
		case badge:
			d := int(math.Round(float64(e.dp(tbD)) * s))
			if d < 1 {
				d = 1
			}
			drawBadge(dst, asset, image.Rect(cx-d/2, cy-d/2, cx-d/2+d, cy-d/2+d))
			ringR := int(math.Round(float64(e.dp(20)) * s))
			if !ocrEnabled {
				fillCircleAA(dst, cx, cy, int(math.Round(float64(e.dp(20))*s)), color.RGBA{8, 8, 10, 150})
				if i == e.hover {
					drawCircleRing(dst, cx, cy, ringR, ringW, color.RGBA{0x66, 0x66, 0x6e, 0xcc})
				}
			} else {
				switch {
				case active || b.action == actCancel:
					drawCircleRing(dst, cx, cy, ringR, ringW, colAccent)
				case i == e.hover:
					drawCircleRing(dst, cx, cy, ringR, ringW, colorDimText)
				}
			}
			if b.action == actOCR {
				e.drawOCRStateMark(dst, cx, cy, int(math.Round(float64(e.dp(21))*s)))
			}
		default:
			ic := colWhite
			if !ocrEnabled {
				fill = color.RGBA{0x24, 0x25, 0x28, 0xff}
				ring = color.RGBA{0x4a, 0x4b, 0x50, 0xff}
				ic = color.RGBA{0x8a, 0x8b, 0x90, 0xff}
			}
			if b.action == actBarcode {
				fill = color.RGBA{0x24, 0x25, 0x28, 0xff}
				if e.barcodeRecognized {
					fill = color.RGBA{0xff, 0x9f, 0x0a, 0xff}
				}
				ic = colWhite
			}
			drawCircleAA(dst, cx, cy, int(math.Round(float64(e.dp(21))*s)), fill, ring, ringW)
			if ocrEnabled && (active || b.action == actCancel) {
				ic = colAccent
			}

			drawIcon(dst, b.icon, cx, cy, int(math.Round(float64(e.dp(24))*s)), ic)
			if b.action == actOCR {
				e.drawOCRStateMark(dst, cx, cy, int(math.Round(float64(e.dp(21))*s)))
			}
		}
	}
}

var colorBubble = colBubble

var paletteNames = []string{"Red", "Orange", "Yellow", "Green", "Blue", "Purple", "White"}

func colorLabel(c color.RGBA) string {
	for i, p := range palette {
		if sameColor(p, c) {
			return paletteNames[i]
		}
	}
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

var toolShortcutKeys = []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "0", "-"}

func buttonLabel(b tbButton) string {
	switch b.kind {
	case 0:
		for i, button := range (&wlEditor{}).toolbarItems() {
			if button.kind != 0 {
				break
			}
			if button.tool == b.tool {
				name := toolName(b.tool)
				if b.tool == ToolText {
					name += " · Enter finishes text"
				}
				if i < len(toolShortcutKeys) {
					return fmt.Sprintf("%s · %s", name, toolShortcutKeys[i])
				}
				return name
			}
		}
		return toolName(b.tool)
	case 2:
		return colorLabel(b.col)
	case 1:
		switch b.action {
		case actToolbarPrev:
			return "Previous tools · Page Up"
		case actToolbarNext:
			return "Next tools · Page Down"
		case actUndo:
			return "Undo"
		case actRedo:
			return "Redo"
		case actCopy:
			return "Copy"
		case actBarcode:
			return "Recognize barcode / QR code"
		case actOCR:
			return "Recognize text"
		case actSettings:
			return "Settings"
		case actVideo:
			return "Record video"
		case actSave:
			return "Save"
		case actCancel:
			return "Exit"
		case actPin:
			return "Pin"
		case actSizeInc:
			return "Increase size"
		case actSizeDec:
			return "Decrease size"
		case actColorPick:
			return "Pick color"
		}
	}
	return ""
}

func (e *wlEditor) drawOCRStateMark(dst *image.RGBA, cx, cy, r int) {
	status := e.ocrStatus
	if status != ocrStatusRecognizing && status != ocrStatusCopying && status != ocrStatusError && status != ocrStatusCopied {
		return
	}
	mx := cx + r*3/5
	my := cy + r*3/5
	mr := max(3, e.dp(6))
	switch status {
	case ocrStatusRecognizing, ocrStatusCopying:
		dot := max(1, e.dp(2))
		step := max(3, e.dp(4))
		for i := -1; i <= 1; i++ {
			fillCircleAA(dst, mx+i*step, my, dot, colWhite)
		}
	case ocrStatusError:
		fillCircleAA(dst, mx, my, mr, colAccent)
		drawLine(dst, image.Pt(mx, my-mr/2), image.Pt(mx, my+mr/5), max(1, e.dp(2)), colWhite)
		fillCircleAA(dst, mx, my+mr/2, max(1, e.dp(1)), colWhite)
	case ocrStatusCopied:
		fillCircleAA(dst, mx, my, mr, color.RGBA{0x2e, 0xb8, 0x5c, 0xff})
		drawLine(dst, image.Pt(mx-mr/2, my), image.Pt(mx-mr/8, my+mr/3), max(1, e.dp(2)), colWhite)
		drawLine(dst, image.Pt(mx-mr/8, my+mr/3), image.Pt(mx+mr/2, my-mr/3), max(1, e.dp(2)), colWhite)
	}
}

func (e *wlEditor) buttonTooltip(b tbButton) string {
	if b.action == actOCR {
		if _, label := e.ocrButtonState(); label != "" {
			return label
		}
		return "Recognize text"
	}
	return buttonLabel(b)
}

func (e *wlEditor) drawTooltip(dst *image.RGBA) {
	if e.toolMenu || e.mode != modeNone || e.hover < 0 || e.hover >= len(e.buttons) {
		return
	}
	b := e.buttons[e.hover]
	label := e.buttonTooltip(b)
	if label == "" {
		return
	}
	size := e.dp(13)
	tw := textWidthSize(label, size)
	padX := e.dp(8)
	h := e.dp(24)
	w := tw + 2*padX
	r, ok := e.tooltipRect(e.hover, w, h)
	if !ok {
		return
	}
	x, y := r.Min.X, r.Min.Y
	fillRoundRect(dst, r, e.dp(7), color.RGBA{0x1d, 0x1e, 0x21, 0xf7})
	drawRoundRectOutline(dst, r, e.dp(7), colBarBor)
	drawText(dst, label, image.Pt(x+padX, y+h/2+size/3), colWhite, size)
}

func (e *wlEditor) tooltipRect(index, w, h int) (image.Rectangle, bool) {
	if index < 0 || index >= len(e.buttons) {
		return image.Rectangle{}, false
	}
	rects, _ := e.toolbarVisuals()
	b := rects[index]
	cx, cy := (b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2
	gap := e.dp(12)
	vertical := false
	baseCX, baseCY := rectCenter(e.buttons[index].rect)
	for i, other := range e.buttons {
		if i != index && !other.rect.Empty() && (other.rect.Min.X+other.rect.Max.X)/2 == baseCX && abs((other.rect.Min.Y+other.rect.Max.Y)/2-baseCY) <= e.dp(tbD+tbGap)*2 {
			vertical = true
			break
		}
	}
	above := image.Rect(cx-w/2, b.Min.Y-gap-h, cx-w/2+w, b.Min.Y-gap)
	below := image.Rect(cx-w/2, b.Max.Y+gap, cx-w/2+w, b.Max.Y+gap+h)
	left := image.Rect(b.Min.X-gap-w, cy-h/2, b.Min.X-gap, cy-h/2+h)
	right := image.Rect(b.Max.X+gap, cy-h/2, b.Max.X+gap+w, cy-h/2+h)
	candidates := []image.Rectangle{above, below}
	if vertical {
		candidates = []image.Rectangle{left, right}
	}
	bounds := image.Rect(e.dp(4), e.dp(4), e.w-e.dp(4), e.h-e.dp(4))
	for _, r := range candidates {
		if !r.In(bounds) || (e.windowSize.X == 0 && r.Overlaps(e.sel)) {
			continue
		}
		clear := true
		for _, other := range rects {
			if r.Overlaps(other.Inset(-e.dp(6))) {
				clear = false
				break
			}
		}
		if clear {
			return r, true
		}
	}
	return image.Rectangle{}, false
}

func (e *wlEditor) toolbarGridCapacity() int {
	d, gap, margin := e.dp(tbD), e.dp(tbGap), e.dp(tbMargin)
	cols := max(1, (e.w-2*margin+gap)/(d+gap))
	height := e.h - 2*margin
	if e.windowSize.X > 0 && !e.canvas.Empty() {
		height = e.h - e.canvas.Max.Y - margin
	}
	if e.windowSize.X == 0 {
		height -= d + gap
	}
	rows := max(1, (height+gap)/(d+gap))
	return max(3, cols*rows)
}

func (e *wlEditor) exitButtonRect() image.Rectangle {
	d, margin := e.dp(tbD), e.dp(tbMargin)
	x, y := e.sel.Max.X+e.dp(tbOffset), e.sel.Min.Y
	if e.windowSize.X > 0 {
		x, y = e.w-margin-d, margin
	}
	x = clampInt(x, margin, max(margin, e.w-margin-d))
	y = clampInt(y, margin, max(margin, e.h-margin-d))
	return image.Rect(x, y, x+d, y+d)
}

func (e *wlEditor) placeExitButton() {
	r := e.exitButtonRect()
	for _, b := range e.buttons {
		if b.rect.Overlaps(r.Inset(-e.dp(tbGap))) {
			e.layoutToolbarGrid(e.visibleToolbarItems())
			break
		}
	}
	e.buttons = append(e.buttons, tbButton{kind: 1, action: actCancel, icon: icoCancel, rect: r})
}

func (e *wlEditor) visibleToolbarItems() []tbButton {
	var all []tbButton
	for _, b := range e.toolbarItems() {
		if b.action != actCancel {
			all = append(all, b)
		}
	}
	capacity := e.toolbarGridCapacity()
	if len(all) <= capacity {
		e.toolbarPage = 0
		return all
	}
	perPage := max(2, capacity-2)
	var pages [][]tbButton
	for first := 0; first < len(all); {
		n := toolbarRunCount(all, first, perPage)
		pages = append(pages, all[first:first+n])
		first += n
	}
	e.toolbarPage = (e.toolbarPage%len(pages) + len(pages)) % len(pages)
	items := append([]tbButton(nil), pages[e.toolbarPage]...)
	return append(items, tbButton{kind: 1, action: actToolbarPrev, icon: icoPrev}, tbButton{kind: 1, action: actToolbarNext, icon: icoNext})
}

func validButtonRects(rects []image.Rectangle) bool {
	for i, r := range rects {
		if r.Empty() {
			return false
		}
		for _, s := range rects[:i] {
			if r.Overlaps(s) {
				return false
			}
		}
	}
	return true
}

func (e *wlEditor) layoutToolbarGrid(items []tbButton) {
	d, gap, margin := e.dp(tbD), e.dp(tbGap), e.dp(tbMargin)
	cols := max(1, (e.w-2*margin+gap)/(d+gap))
	e.buttons = nil
	for first, row := 0, 0; first < len(items); row++ {
		n := toolbarRunCount(items, first, cols)
		if n == 0 {
			n = 1
		}
		width := n*d + (n-1)*gap
		x := (e.w - width) / 2
		y := e.h - margin - d - row*(d+gap)
		if image.Rect(x, y, x+width, y+d).Overlaps(e.exitButtonRect().Inset(-gap)) {
			n = toolbarRunCount(items, first, max(0, (e.exitButtonRect().Min.X-gap-margin+gap)/(d+gap)))
			if n == 0 {
				continue
			}
			width = n*d + (n-1)*gap
			x = margin
		}
		for i := 0; i < n; i++ {
			b := items[first+i]
			b.rect = image.Rect(x+i*(d+gap), y, x+i*(d+gap)+d, y+d)
			e.buttons = append(e.buttons, b)
		}
		first += n
	}
}

func toolbarClamp(value, low, high int) int {
	return max(low, min(value, high))
}

func (e *wlEditor) layoutLegacyToolbar() {
	if e.sel.Empty() {
		e.buttons = nil
		return
	}
	defer e.placeExitButton()
	items := e.visibleToolbarItems()
	n := len(items)
	d := e.dp(tbD)
	gap := e.dp(tbGap)
	margin := e.dp(tbMargin)
	offset := e.dp(tbOffset)
	step := d + gap
	rects := make([]image.Rectangle, n)
	idx := 0

	placeH := func(centerX, y int) {
		if y < margin || y+d > e.h-margin {
			return
		}
		cap := (e.w-2*margin-d)/step + 1
		if c2 := (e.sel.Dx() + gap) / step; e.windowSize.X == 0 && c2 > 0 && c2 < cap {
			cap = c2
		}
		k := toolbarRunCount(items, idx, cap)
		if k <= 0 {
			return
		}
		total := (k-1)*step + d
		x0 := centerX - total/2
		if x0 < margin {
			x0 = margin
		}
		if x0+total > e.w-margin {
			x0 = e.w - margin - total
		}
		for i := 0; i < k; i++ {
			x := x0 + i*step
			rects[idx] = image.Rect(x, y, x+d, y+d)
			idx++
		}
	}
	placeV := func(x, centerY int) {
		if x < margin || x+d > e.w-margin {
			return
		}
		cap := (e.h-2*margin-d)/step + 1
		if c2 := (e.sel.Dy() + gap) / step; c2 > 0 && c2 < cap {
			cap = c2
		}
		k := toolbarRunCount(items, idx, cap)
		if k <= 0 {
			return
		}
		total := (k-1)*step + d
		y0 := centerY - total/2
		if y0 < margin {
			y0 = margin
		}
		if y0+total > e.h-margin {
			y0 = e.h - margin - total
		}
		reserved := e.exitButtonRect().Inset(-gap)
		if image.Rect(x, y0, x+d, y0+total).Overlaps(reserved) {
			y0 = reserved.Max.Y
			if y0+total > e.h-margin {
				return
			}
		}
		for i := 0; i < k; i++ {
			y := y0 + i*step
			rects[idx] = image.Rect(x, y, x+d, y+d)
			idx++
		}
	}

	cx := (e.sel.Min.X + e.sel.Max.X) / 2
	cy := (e.sel.Min.Y + e.sel.Max.Y) / 2

	if e.windowSize.X > 0 {
		for row := 0; idx < n; row++ {
			y := e.h - margin - d - row*step
			if y < margin {
				break
			}
			placeH(cx, y)
		}
		e.buttons = e.buttons[:0]
		for i, it := range items {
			if rects[i].Empty() {
				continue
			}
			it.rect = rects[i]
			e.buttons = append(e.buttons, it)
		}
		return
	}

	if e.sel.Max.Y+offset+d <= e.h-margin {
		placeH(cx, e.sel.Max.Y+offset)
	}
	if idx < n && e.sel.Max.X+offset+d <= e.w-margin {
		placeV(e.sel.Max.X+offset, cy)
	}
	if idx < n && e.sel.Min.Y-offset-d >= margin {
		placeH(cx, e.sel.Min.Y-offset-d)
	}
	if idx < n && e.sel.Min.X-offset-d >= margin {
		placeV(e.sel.Min.X-offset-d, cy)
	}
	for row := 0; idx < n && row < 6; row++ {
		y := e.sel.Max.Y - offset - d - row*step
		if y < margin {
			y = margin + row*step
		}
		before := idx
		placeH(cx, y)
		if idx == before {
			break
		}
	}

	if !validButtonRects(rects) {
		e.layoutToolbarGrid(items)
		return
	}
	e.buttons = e.buttons[:0]
	for i, it := range items {
		it.rect = rects[i]
		e.buttons = append(e.buttons, it)
	}
}
