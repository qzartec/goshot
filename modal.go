package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"time"
)

func (e *wlEditor) modalOutput(cmd *exec.Cmd) ([]byte, error) {
	if e.display == nil {
		return cmd.Output()
	}
	e.idle.advance(time.Now(), true)
	e.modal = true
	defer func() { e.idle.advance(time.Now(), false); e.modal = false }()
	ctx := e.display.Context()
	done := false
	wake, err := e.newWake(func() { done = true })
	if err != nil {
		return nil, err
	}
	closed := e.closed
	type result struct {
		data []byte
		err  error
	}
	var output bytes.Buffer
	cmd.Stdout = &output
	results := make(chan result, 1)
	if err := cmd.Start(); err != nil {
		wake.done = func() {}
		go func() {
			select {
			case <-wake.ready:
				_ = ctx.WriteMsg(wake.request, nil)
			case <-closed:
			}
		}()
		return nil, err
	}
	go func() {
		err := cmd.Wait()
		results <- result{data: output.Bytes(), err: err}
		select {
		case <-wake.ready:
			_ = ctx.WriteMsg(wake.request, nil)
		case <-closed:
		}
	}()
	for !done && !e.done {
		if err := ctx.Dispatch(); err != nil {
			_ = cmd.Process.Kill()
			return nil, fmt.Errorf("wait for dialog: %w", err)
		}
	}
	if e.done {
		_ = cmd.Process.Kill()
		return nil, ErrCancelled
	}
	res := <-results
	return res.data, res.err
}
