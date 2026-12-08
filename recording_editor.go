package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

func (e *wlEditor) recordFromEditor(ctx context.Context, record func(context.Context) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	e.done, e.err = false, nil
	e.modal = true
	e.idleGeneration++
	e.idle.advance(time.Now(), true)
	defer func() { e.modal = false; e.idle.advance(time.Now(), false) }()
	if e.display == nil {
		return record(ctx)
	}
	stopWatching := e.watchContext(ctx)
	defer stopWatching()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	e.recordingHidden = true
	for _, s := range e.screens {
		_ = s.surface.Attach(nil, 0, 0)
		_ = s.surface.Commit()
		s.configured = false
	}
	wake, err := e.newWake(func() {})
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	finished := false
	wake.done = func() { finished = true }
	results := make(chan error, 1)
	wayland := e.display.Context()
	closed := e.closed
	taskDone := make(chan struct{})
	defer func() { stopWatching(); cancel(); <-taskDone }()
	go func() {
		defer close(taskDone)
		results <- record(ctx)
		select {
		case <-wake.ready:
			_ = wayland.WriteMsg(wake.request, nil)
		case <-closed:
		case <-ctx.Done():
		}
	}()
	for !finished && !e.done {
		if err := wayland.Dispatch(); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if e.done {
		if e.err != nil {
			return e.err
		}
		return ErrCancelled
	}
	err = <-results
	if lease, ok := ctx.Value(captureSessionKey{}).(*captureSession); ok && lease.released.Load() {
		return err
	}
	if err == nil {
		return nil
	}
	remapCtx, cancelRemap := context.WithTimeout(ctx, 5*time.Second)
	stopRemap := e.watchContext(remapCtx)
	defer func() { stopRemap(); cancelRemap() }()
	e.recordingHidden = false
	e.presented, e.motionPending, e.needsRedraw = false, false, false
	for _, s := range e.screens {
		s.damage = s.rect
		s.dirty = true
	}
	for _, s := range e.screens {
		if err := e.restoreScreenState(s); err != nil {
			if remapCtx.Err() != nil {
				e.done = true
				e.err = fmt.Errorf("restore editor: %w", remapCtx.Err())
				return e.err
			}
			e.done = true
			e.err = err
			return err
		}
		_ = s.surface.Commit()
	}
	for _, s := range e.screens {
		for !s.configured {
			if dispatchErr := wayland.Dispatch(); dispatchErr != nil {
				if remapCtx.Err() != nil {
					e.done = true
					e.err = fmt.Errorf("restore editor: %w", remapCtx.Err())
					return e.err
				}
				if ctx.Err() != nil {
					return ctx.Err()
				}
				e.done = true
				e.err = dispatchErr
				return dispatchErr
			}
			if e.done {
				return ErrCancelled
			}
		}
	}
	e.result = nil
	e.done, e.err = false, nil
	if !errors.Is(err, ErrCancelled) {
		fmt.Fprintf(os.Stderr, "goshot: recording: %v\n", err)
		e.setOCRNotice("Failed to start recording: " + err.Error())
	}
	e.compose(true)
	e.flush()
	return err
}
