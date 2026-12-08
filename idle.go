package main

import (
	"fmt"
	"image"
	"time"
)

const captureIdleLimit = 10 * time.Minute
const captureIdleWarning = 30 * time.Second

type idleClock struct {
	last      time.Time
	remaining time.Duration
	paused    bool
}

func (c *idleClock) reset(now time.Time) {
	c.last, c.remaining = now, captureIdleLimit
}
func (c *idleClock) advance(now time.Time, paused bool) time.Duration {
	if c.last.IsZero() {
		c.reset(now)
	}
	if !paused && !c.paused {
		c.remaining -= max(0, now.Sub(c.last))
	}
	c.last, c.paused = now, paused
	return max(0, c.remaining)
}
func idleCountdown(remaining time.Duration) string {
	if remaining > captureIdleWarning {
		return ""
	}
	return fmt.Sprintf("Capture closes in %ds · Move or press any key to keep it", int((remaining+time.Second-1)/time.Second))
}
func (e *wlEditor) idleInput(now time.Time) {
	e.idle.reset(now)
	if e.idleWarning != "" {
		e.idleWarning = ""
		e.composeUI()
	}
}
func (e *wlEditor) idleTick(now time.Time) {
	paused := e.textEditing || e.sizeEdit != 0 || e.modal || (e.ocrModels != nil && e.ocrModels.isRunning())
	remaining := e.idle.advance(now, paused)
	warning := ""
	if !paused {
		warning = idleCountdown(remaining)
	}
	if remaining == 0 && !paused {
		e.done, e.err = true, ErrCancelled
		return
	}
	if warning != e.idleWarning {
		e.idleWarning = warning
		e.composeUI()
	}
}
func (e *wlEditor) scheduleIdle() {
	generation := e.idleGeneration
	e.after(time.Second, func() {
		if generation != e.idleGeneration {
			return
		}
		e.idleTick(time.Now())
		if !e.done {
			e.scheduleIdle()
		}
	})
}
func (e *wlEditor) drawIdleWarning(dst *image.RGBA) {
	if e.idleWarning == "" {
		return
	}
	drawText(dst, e.idleWarning, image.Pt(e.dp(24), e.dp(40)), colWhite, e.dp(18))
}
