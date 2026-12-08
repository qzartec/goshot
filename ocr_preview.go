package main

import (
	"context"
	"image"
	"image/color"
	"time"
	"unicode"
)

type ocrTextPreview struct {
	codeType           string
	text               []rune
	start, end, scroll int
	dragging           bool
	waiting            bool
	anchor             int
	press              image.Point
	cachedLines        []ocrPreviewLine
	cachedWidth        int
	cachedFontSize     int
	cachedLen          int
}

type ocrPreviewLine struct{ start, end int }

func (e *wlEditor) ocrPreviewBox() image.Rectangle {
	r := e.ocrNoticeRect()
	return image.Rect(r.Min.X+e.dp(24), r.Min.Y+e.dp(60), r.Max.X-e.dp(24), r.Max.Y-e.dp(60))
}

func (e *wlEditor) closeOCRPreview() {
	e.ocrPreview = nil
	e.ocrNotice = ""
	e.ocrNoticeTill = time.Time{}
	e.composeUI()
	e.flush()
}
func (e *wlEditor) ocrPreviewCloseButton() image.Rectangle {
	r := e.ocrNoticeRect()
	return image.Rect(r.Max.X-e.dp(72), r.Min.Y+e.dp(8), r.Max.X-e.dp(8), r.Min.Y+e.dp(44))
}
func (e *wlEditor) ocrPreviewCopyButton() image.Rectangle {
	box := e.ocrPreviewBox()
	size := e.dp(36)
	return image.Rect(box.Max.X-size, box.Max.Y+e.dp(10), box.Max.X, box.Max.Y+e.dp(10)+size)
}

func (p *ocrTextPreview) selectedText() string {
	if p == nil {
		return ""
	}
	lo, hi := min(p.start, p.end), max(p.start, p.end)
	return string(p.text[lo:hi])
}

func (e *wlEditor) ocrPreviewLines() []ocrPreviewLine {
	p := e.ocrPreview
	if p == nil {
		return nil
	}
	width := max(1, e.ocrPreviewBox().Dx()-e.dp(20))
	fontSize := e.dp(16)
	if p.cachedLines != nil && p.cachedWidth == width && p.cachedFontSize == fontSize && p.cachedLen == len(p.text) {
		return p.cachedLines
	}
	lines := []ocrPreviewLine{}
	start := 0
	for i := 0; i < len(p.text); i++ {
		if p.text[i] == '\n' {
			lines = append(lines, ocrPreviewLine{start, i})
			start = i + 1
		} else if i > start && textWidthSize(string(p.text[start:i+1]), fontSize) > width {
			lines = append(lines, ocrPreviewLine{start, i})
			start = i
		}
	}
	lines = append(lines, ocrPreviewLine{start, len(p.text)})
	p.cachedLines = lines
	p.cachedWidth = width
	p.cachedFontSize = fontSize
	p.cachedLen = len(p.text)
	return lines
}

func (e *wlEditor) ocrPreviewIndex(x, y int) int {
	b := e.ocrPreviewBox().Inset(e.dp(10))
	lines := e.ocrPreviewLines()
	if len(lines) == 0 {
		return 0
	}
	row := max(0, min(len(lines)-1, (y-b.Min.Y+e.ocrPreview.scroll)/e.dp(24)))
	l := lines[row]
	fontSize := e.dp(16)
	for i := l.start; i < l.end; i++ {
		left := textWidthSize(string(e.ocrPreview.text[l.start:i]), fontSize)
		right := textWidthSize(string(e.ocrPreview.text[l.start:i+1]), fontSize)
		if x-b.Min.X < (left+right)/2 {
			return i
		}
	}
	return l.end
}

func (e *wlEditor) ocrPreviewWord(x, y int) (int, int, bool) {
	p := e.ocrPreview
	b := e.ocrPreviewBox().Inset(e.dp(10))
	offset := y - b.Min.Y + p.scroll
	lines := e.ocrPreviewLines()
	if offset < 0 || offset/e.dp(24) >= len(lines) || x < b.Min.X {
		return 0, 0, false
	}
	l := lines[offset/e.dp(24)]
	for i := l.start; i < l.end; i++ {
		if x-b.Min.X >= textWidthSize(string(p.text[l.start:i+1]), e.dp(16)) {
			continue
		}
		word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) }
		if !word(p.text[i]) {
			return 0, 0, false
		}
		a, z := i, i+1
		for a > 0 && word(p.text[a-1]) {
			a--
		}
		for z < len(p.text) && word(p.text[z]) {
			z++
		}
		return a, z, true
	}
	return 0, 0, false
}

func (e *wlEditor) refreshOCRPreviewTimer(x, y int) bool {
	if e.ocrPreview == nil || (!e.ocrPreview.dragging && !image.Pt(x, y).In(e.ocrNoticeRect())) {
		return false
	}
	e.restartOCRNoticeTimer()
	return true
}

func (e *wlEditor) ocrPreviewMotion(x, y int) {
	e.refreshOCRPreviewTimer(x, y)
	p := e.ocrPreview
	if p == nil || !p.dragging || image.Pt(x, y).In(e.ocrPreviewCopyButton()) || p.press == image.Pt(x, y) {
		return
	}
	p.start = p.anchor
	p.end = e.ocrPreviewIndex(x, y)
}

func (e *wlEditor) ocrPreviewPress(x, y, button int) bool {
	p := e.ocrPreview
	if p == nil {
		return false
	}
	if image.Pt(x, y).In(e.ocrPreviewCloseButton()) {
		e.closeOCRPreview()
		return true
	}
	if !image.Pt(x, y).In(e.ocrNoticeRect()) {
		e.closeOCRPreview()
		return false
	}
	e.lastX, e.lastY = x, y
	if e.refreshOCRPreviewTimer(x, y) {
		e.composeUI()
		e.flush()
	}
	if button == 1 && image.Pt(x, y).In(e.ocrPreviewCopyButton()) {
		e.copyOCRPreviewSelection(true)
		return true
	}
	if p.waiting {
		return true
	}
	if button == 1 && image.Pt(x, y).In(e.ocrPreviewBox()) && e.ocrStatus != ocrStatusCopying {
		p.start = e.ocrPreviewIndex(x, y)
		p.end = p.start
		p.anchor = p.start
		p.press = image.Pt(x, y)
		if a, b, ok := e.ocrPreviewWord(x, y); ok {
			p.start, p.end = a, b
		}
		p.dragging = true
		e.composeUI()
		e.flush()
	}
	return true
}

func (e *wlEditor) ocrPreviewRelease(x, y, button int) bool {
	p := e.ocrPreview
	if p == nil {
		return false
	}
	e.refreshOCRPreviewTimer(x, y)
	if button != 1 || !p.dragging {
		return true
	}
	e.ocrPreviewMotion(x, y)
	lo, hi := min(p.start, p.end), max(p.start, p.end)
	if lo == hi {
		p.waiting = true
		return true
	}
	p.dragging = false
	p.waiting = false
	if p.codeType != "" {
		e.composeUI()
		e.flush()
		return true
	}
	e.copyOCRPreviewSelection(false)
	return true
}

func (e *wlEditor) copyOCRPreviewSelection(closeOnSuccess bool) {
	p := e.ocrPreview
	text := p.selectedText()
	if text == "" || e.ocrStatus == ocrStatusCopying {
		return
	}
	p.dragging = false
	p.waiting = false
	e.restartOCRNoticeTimer()
	generation := e.ocrGen
	e.ocrStatus = ocrStatusCopying
	e.ocrCopySeq++
	seq := e.ocrCopySeq
	e.ocrCopyUntil = time.Now().Add(ocrClipboardTotalTimeout + time.Second)
	doneCh := make(chan ocrCopyResult, 1)
	e.ocrCopyDone = doneCh
	go func() {
		err := copyOCRText(context.Background(), text)
		select {
		case doneCh <- ocrCopyResult{seq: seq, generation: generation, text: text, selection: true, closeOnSuccess: closeOnSuccess, err: err}:
		default:
		}
	}()
	e.scheduleOCRCopyPoll()
	e.composeUI()
	e.flush()
}

func (e *wlEditor) ocrPreviewScroll(delta int) {
	p := e.ocrPreview
	if p == nil {
		return
	}
	e.refreshOCRPreviewTimer(e.lastX, e.lastY)
	limit := max(0, len(e.ocrPreviewLines())*e.dp(24)-e.ocrPreviewBox().Inset(e.dp(10)).Dy())
	p.scroll = max(0, min(limit, p.scroll+delta))
	if p.dragging {
		e.ocrPreviewMotion(e.lastX, e.lastY)
	}
	e.composeUI()
	e.flush()
}

func (e *wlEditor) drawOCRPreview(dst *image.RGBA) {
	p := e.ocrPreview
	r := e.ocrNoticeRect()
	box := e.ocrPreviewBox()
	drawText(dst, truncateText(e.ocrNotice, e.dp(20), r.Dx()-e.dp(120)), image.Pt(r.Min.X+e.dp(24), r.Min.Y+e.dp(36)), colWhite, e.dp(20))
	drawText(dst, "Close", e.ocrPreviewCloseButton().Min.Add(image.Pt(0, e.dp(24))), colWhite, e.dp(14))
	fillRoundRect(dst, box, e.dp(6), color.RGBA{25, 26, 29, 255})
	clip := dst.SubImage(box.Inset(e.dp(8))).(*image.RGBA)
	lo, hi := min(p.start, p.end), max(p.start, p.end)
	for row, l := range e.ocrPreviewLines() {
		x := box.Min.X + e.dp(10)
		y := box.Min.Y + e.dp(10) + row*e.dp(24) - p.scroll
		if y+e.dp(24) < clip.Bounds().Min.Y || y >= clip.Bounds().Max.Y {
			continue
		}
		a, b := max(lo, l.start), min(hi, l.end)
		if a < b {
			left := x + textWidthSize(string(p.text[l.start:a]), e.dp(16))
			right := x + textWidthSize(string(p.text[l.start:b]), e.dp(16))
			fillRect(clip, image.Rect(left, y, right, y+e.dp(24)), color.RGBA{46, 99, 170, 255})
		}
		drawText(clip, string(p.text[l.start:l.end]), image.Pt(x, y+e.dp(18)), colWhite, e.dp(16))
	}
	footer := "Select part of the text to copy just that selection."
	if p.codeType != "" {
		footer = "Detected: " + p.codeType
	}
	drawText(dst, truncateText(footer, e.dp(12), e.ocrPreviewCopyButton().Min.X-r.Min.X-e.dp(36)), image.Pt(r.Min.X+e.dp(24), r.Max.Y-e.dp(26)), colorDimText, e.dp(12))

	button := e.ocrPreviewCopyButton()
	enabled := p.selectedText() != "" && e.ocrStatus != ocrStatusCopying
	bg := color.RGBA{48, 49, 54, 255}
	if enabled && image.Pt(e.lastX, e.lastY).In(button) {
		bg = color.RGBA{65, 69, 78, 255}
	}
	fillRoundRect(dst, button, e.dp(6), bg)
	ink := colorDimText
	if enabled {
		ink = colWhite
	}
	center := button.Min.Add(button.Max).Div(2)
	drawIcon(dst, icoCopy, center.X, center.Y, e.dp(22), ink)

}
