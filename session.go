package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
)

type captureSessionKey struct{}
type captureSession struct {
	released atomic.Bool
	once     sync.Once
	file     *os.File
	listener net.Listener
	socket   string
}

func sessionDirectory() (string, error) {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		return "", errors.New("XDG_RUNTIME_DIR is required for capture coordination")
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
		return "", errors.New("XDG_RUNTIME_DIR must be a private directory")
	}
	return dir, nil
}
func acquireSession(ctx context.Context, kind string, cancel context.CancelFunc) (*captureSession, error) {
	dir, err := sessionDirectory()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "goshot-"+kind)
	fd, err := unix.Open(path+".lock", unix.O_CREAT|unix.O_RDWR|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path+".lock")
	s := &captureSession{file: f, socket: path + ".sock"}
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	for {
		err = flockRetry(fd, unix.LOCK_EX|unix.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, unix.EWOULDBLOCK) {
			f.Close()
			return nil, err
		}
		if kind == "record" {
			f.Close()
			return nil, errors.New("a recording is already running")
		}
		conn, dialErr := net.DialTimeout("unix", s.socket, 100*time.Millisecond)
		if dialErr == nil {
			conn.Close()
		}
		timer := time.NewTimer(20 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			f.Close()
			return nil, ctx.Err()
		case <-deadline.C:
			timer.Stop()
			f.Close()
			return nil, errors.New("previous capture did not close")
		case <-timer.C:
		}
	}
	s.setMode(kind)
	if kind == "record" {
		return s, nil
	}
	_ = os.Remove(s.socket)
	s.listener, err = net.Listen("unix", s.socket)
	if err != nil {
		s.Close()
		return nil, fmt.Errorf("listen for capture replacement: %w", err)
	}
	go func() {
		for {
			conn, err := s.listener.Accept()
			if err != nil {
				return
			}
			conn.Close()
			cancel()
		}
	}()
	return s, nil
}
func (s *captureSession) Close() {
	s.once.Do(func() {
		s.released.Store(true)
		if s.listener != nil {
			s.listener.Close()
			os.Remove(s.socket)
		}
		_ = flockRetry(int(s.file.Fd()), unix.LOCK_UN)
		s.file.Close()
	})
}

func (s *captureSession) setMode(kind string) {
	data, _ := json.Marshal(struct {
		PID  int    `json:"pid"`
		Kind string `json:"kind"`
	}{os.Getpid(), kind})
	_ = s.file.Truncate(0)
	_, _ = s.file.WriteAt(data, 0)
}
func setCaptureMode(ctx context.Context, kind string) {
	if s, ok := ctx.Value(captureSessionKey{}).(*captureSession); ok {
		s.setMode(kind)
	}
}

func beginCaptureSession(ctx context.Context) (context.Context, func(), error) {
	sessionCtx, cancelCause := context.WithCancelCause(ctx)
	cancel := func() { cancelCause(ErrCancelled) }
	session, err := acquireSession(ctx, "editor", cancel)
	if err != nil {
		cancel()
		return ctx, func() {}, err
	}
	return context.WithValue(sessionCtx, captureSessionKey{}, session), func() { session.Close(); cancel() }, nil
}

func captureSessionResult(ctx context.Context, err error) error {
	if errors.Is(err, context.Canceled) && errors.Is(context.Cause(ctx), ErrCancelled) {
		return ErrCancelled
	}
	return err
}

func registerPinSession() (func(), error) {
	dir, err := sessionDirectory()
	if err != nil {
		return nil, err
	}
	file, err := os.CreateTemp(dir, "goshot-pin-*.state")
	if err != nil {
		return nil, err
	}
	data, _ := json.Marshal(struct {
		PID  int    `json:"pid"`
		Kind string `json:"kind"`
	}{os.Getpid(), "pin"})
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		os.Remove(file.Name())
		return nil, err
	}
	return func() { _ = os.Remove(file.Name()) }, nil
}
