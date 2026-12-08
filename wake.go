package main

import (
	"github.com/rajveermalviya/go-wayland/wayland/client"
	"time"
)

type delayedWake struct {
	callback *client.Callback
	request  []byte
	ready    chan struct{}
	armed    bool
	arm      func()
	done     func()
}

func (e *wlEditor) newWake(done func()) (*delayedWake, error) {
	ctx := e.display.Context()
	cb := client.NewCallback(ctx)
	w := &delayedWake{callback: cb, request: make([]byte, 12), ready: make(chan struct{}), done: done}
	client.PutUint32(w.request, e.display.ID())
	client.PutUint32(w.request[4:], 12<<16)
	client.PutUint32(w.request[8:], cb.ID())
	if e.wakes == nil {
		e.wakes = map[uint32]*delayedWake{}
	}
	e.wakes[cb.ID()] = w
	cb.SetDoneHandler(func(client.CallbackDoneEvent) {
		if w.armed && !e.done {
			w.done()
		}
	})
	if err := ctx.WriteMsg(w.request, nil); err != nil {
		delete(e.wakes, cb.ID())
		ctx.Unregister(cb)
		return nil, err
	}
	return w, nil
}
func (e *wlEditor) deletedID(ev client.DisplayDeleteIdEvent) {
	if w := e.wakes[ev.Id]; w != nil {
		if !w.armed {
			w.armed = true
			close(w.ready)
			if w.arm != nil {
				w.arm()
			}
			return
		}
		delete(e.wakes, ev.Id)
	}
	if p := e.display.Context().GetProxy(ev.Id); p != nil {
		e.display.Context().Unregister(p)
	}
}
func (e *wlEditor) after(delay time.Duration, fn func()) {
	if e.display == nil {
		return
	}
	deadline := time.Now().Add(delay)
	var timer *time.Timer
	w, err := e.newWake(func() { delete(e.timers, timer); fn() })
	if err != nil {
		return
	}
	w.arm = func() {
		if e.done {
			return
		}
		if e.timers == nil {
			e.timers = map[*time.Timer]struct{}{}
		}
		ctx := e.display.Context()
		timer = time.AfterFunc(max(0, time.Until(deadline)), func() { _ = ctx.WriteMsg(w.request, nil) })
		e.timers[timer] = struct{}{}
	}
}
