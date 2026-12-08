package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

const screenCastIface = "org.freedesktop.portal.ScreenCast"

func (p *portal) request(ctx context.Context, method string, args ...any) (map[string]dbus.Variant, error) {
	token := "goshot" + randToken()
	handle := requestPath(p.sender, token)
	opts := args[len(args)-1].(map[string]dbus.Variant)
	opts["handle_token"] = dbus.MakeVariant(token)
	signals := make(chan *dbus.Signal, 8)
	p.conn.Signal(signals)
	defer p.conn.RemoveSignal(signals)
	match := []dbus.MatchOption{dbus.WithMatchSender(portalDest), dbus.WithMatchInterface(requestIface), dbus.WithMatchMember("Response")}
	if err := p.conn.AddMatchSignal(match...); err != nil {
		return nil, fmt.Errorf("subscribe to capture response: %w", err)
	}
	defer p.conn.RemoveMatchSignal(match...)
	var returned dbus.ObjectPath
	if err := p.conn.Object(portalDest, portalPath).CallWithContext(ctx, screenCastIface+"."+method, 0, args...).Store(&returned); err != nil {
		return nil, portalCallError(err)
	}
	completed := false
	defer func() {
		if completed || !returned.IsValid() {
			return
		}
		closeCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		p.conn.Object(portalDest, returned).CallWithContext(closeCtx, requestIface+".Close", 0)
	}()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case sig, ok := <-signals:
			if !ok {
				return nil, fmt.Errorf("capture portal disconnected")
			}
			if sig == nil || (sig.Path != handle && sig.Path != returned) {
				continue
			}
			completed = true
			if len(sig.Body) != 2 {
				return nil, fmt.Errorf("invalid capture response")
			}
			code, ok := sig.Body[0].(uint32)
			if !ok {
				return nil, fmt.Errorf("invalid capture response code")
			}
			if code == 1 {
				return nil, ErrCancelled
			}
			if code != 0 {
				return nil, fmt.Errorf("capture portal returned code %d", code)
			}
			values, ok := sig.Body[1].(map[string]dbus.Variant)
			if !ok {
				return nil, fmt.Errorf("invalid capture response values")
			}
			return values, nil
		}
	}
}

type castStream struct {
	Node       uint32
	Properties map[string]dbus.Variant
}

type castSession struct {
	portal *portal
	path   dbus.ObjectPath
	remote *os.File
	node   uint32
	nodes  []castStream
	closed bool
}

func (s *castSession) close() {
	if s.closed {
		return
	}
	s.closed = true
	if s.remote != nil {
		s.remote.Close()
		s.remote = nil
	}
	if s.path.IsValid() && s.portal != nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		s.portal.conn.Object(portalDest, s.path).CallWithContext(ctx, "org.freedesktop.portal.Session.Close", 0)
	}
	if s.portal != nil {
		s.portal.Close()
		s.portal = nil
	}
}
func openCast(ctx context.Context, source uint32) (*castSession, error) {
	return openCastMany(ctx, source, false)
}
func openCastMany(ctx context.Context, source uint32, multiple bool) (*castSession, error) {
	p, err := openPortal()
	if err != nil {
		return nil, err
	}
	s := &castSession{portal: p}
	fail := func(err error) (*castSession, error) { s.close(); return nil, err }
	response, err := p.request(ctx, "CreateSession", map[string]dbus.Variant{"session_handle_token": dbus.MakeVariant("goshot" + randToken())})
	if err != nil {
		return fail(err)
	}
	if err := response["session_handle"].Store(&s.path); err != nil {
		return fail(fmt.Errorf("invalid capture session: %w", err))
	}
	_, err = p.request(ctx, "SelectSources", s.path, map[string]dbus.Variant{"types": dbus.MakeVariant(source), "multiple": dbus.MakeVariant(multiple), "cursor_mode": dbus.MakeVariant(uint32(2))})
	if err != nil {
		return fail(err)
	}
	response, err = p.request(ctx, "Start", s.path, "", map[string]dbus.Variant{})
	if err != nil {
		return fail(err)
	}
	var streams []castStream
	if err := response["streams"].Store(&streams); err != nil {
		return fail(fmt.Errorf("invalid capture streams: %w", err))
	}
	if len(streams) == 0 {
		return fail(fmt.Errorf("expected one capture stream, got %d", len(streams)))
	}
	s.node = streams[0].Node
	s.nodes = streams
	if !multiple {
		var fd dbus.UnixFD
		if err := p.conn.Object(portalDest, portalPath).CallWithContext(ctx, screenCastIface+".OpenPipeWireRemote", 0, s.path, map[string]dbus.Variant{}).Store(&fd); err != nil {
			return fail(fmt.Errorf("open PipeWire connection: %w", err))
		}
		s.remote = os.NewFile(uintptr(fd), "goshot-pipewire")
	}
	return s, nil
}

//go:embed helpers/window_deck.py
var windowDeckScript string

//go:embed helpers/window_snapshot.py
var windowSnapshotScript string

type windowFrameGeometry struct {
	CanvasWidth  int `json:"canvas_width"`
	CanvasHeight int `json:"canvas_height"`
	Width        int `json:"width"`
	Height       int `json:"height"`
}

func (g windowFrameGeometry) logical(canvas image.Point) image.Point {
	if canvas.X <= 0 || canvas.Y <= 0 || g.CanvasWidth <= 0 || g.CanvasHeight <= 0 {
		return image.Point{}
	}
	return image.Pt(int(math.Round(float64(canvas.X)*float64(g.Width)/float64(g.CanvasWidth))), int(math.Round(float64(canvas.Y)*float64(g.Height)/float64(g.CanvasHeight))))
}
func captureWindowFrame(ctx context.Context, session *castSession, node uint32, path string) (windowFrameGeometry, error) {
	var geometry windowFrameGeometry
	var fd dbus.UnixFD
	if err := session.portal.conn.Object(portalDest, portalPath).CallWithContext(ctx, screenCastIface+".OpenPipeWireRemote", 0, session.path, map[string]dbus.Variant{}).Store(&fd); err != nil {
		return geometry, fmt.Errorf("open window stream: %w", err)
	}
	remote := os.NewFile(uintptr(fd), "window-stream")
	defer remote.Close()
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return geometry, fmt.Errorf("create window screenshot: %w", err)
	}
	defer file.Close()
	complete := false
	defer func() {
		if !complete {
			_ = os.Remove(path)
		}
	}()

	cmd := exec.CommandContext(ctx, "python3", "-c", videoRegionScript+"\n"+windowSnapshotScript, path, strconv.FormatUint(uint64(node), 10))
	cmd.ExtraFiles = []*os.File{remote, file}
	var output, diagnostics bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &diagnostics
	if err := cmd.Run(); err != nil {
		return geometry, fmt.Errorf("capture window frame: %w: %s", err, diagnostics.String())
	}
	if err := json.Unmarshal(output.Bytes(), &geometry); err != nil {
		return geometry, fmt.Errorf("decode window frame geometry: %w", err)
	}
	if geometry.CanvasWidth <= 0 || geometry.CanvasHeight <= 0 || geometry.Width <= 0 || geometry.Height <= 0 || geometry.Width > geometry.CanvasWidth || geometry.Height > geometry.CanvasHeight {
		return geometry, fmt.Errorf("invalid window frame geometry")
	}
	if err := file.Sync(); err != nil {
		return geometry, fmt.Errorf("sync window screenshot: %w", err)
	}
	complete = true
	return geometry, nil
}

type capturedWindow struct {
	data    []byte
	logical image.Point
}

func captureWindow(ctx context.Context) ([]byte, error) {
	result, err := captureWindowResult(ctx)
	if err != nil {
		return nil, err
	}
	return result.data, nil
}

func streamLogicalSize(stream castStream) image.Point {
	var size struct{ Width, Height int32 }
	if value, ok := stream.Properties["size"]; ok && value.Store(&size) == nil && size.Width > 0 && size.Height > 0 {
		return image.Pt(int(size.Width), int(size.Height))
	}
	return image.Point{}
}

func captureWindowResult(ctx context.Context) (*capturedWindow, error) {
	setCaptureMode(ctx, "gallery")
	timeout := 60 * time.Second
	if opts, ok := ctx.Value(captureOptionsKey{}).(options); ok && opts.timeout > 0 {
		timeout = time.Duration(opts.timeout) * time.Second
	}
	portalCtx, cancel := context.WithTimeout(ctx, timeout)
	session, err := openCastMany(portalCtx, 2, true)
	cancel()
	if err != nil {
		return nil, err
	}
	defer session.close()
	dir, err := os.MkdirTemp("", "goshot-windows-")
	if err != nil {
		return nil, fmt.Errorf("create window gallery: %w", err)
	}
	defer os.RemoveAll(dir)
	paths := make([]string, len(session.nodes))
	errs := make([]error, len(paths))
	geometry := make([]windowFrameGeometry, len(paths))
	var workers sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i, stream := range session.nodes {
		paths[i] = filepath.Join(dir, strconv.Itoa(i+1)+".png")
		workers.Go(func() {
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
				errs[i] = ctx.Err()
				return
			}
			defer func() { <-slots }()
			shotCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			geometry[i], errs[i] = captureWindowFrame(shotCtx, session, stream.Node, paths[i])
		})
	}
	workers.Wait()
	session.close()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	geometryByPath := make(map[string]windowFrameGeometry, len(paths))
	for i, path := range paths {
		geometryByPath[path] = geometry[i]
	}
	paths, session.nodes, err = successfulWindowFrames(paths, session.nodes, errs)
	if err != nil {
		return nil, err
	}
	path := paths[0]
	selectedIndex := 0
	if len(paths) > 1 {
		args := append([]string{"-c", windowDeckScript}, paths...)
		cmd := exec.CommandContext(ctx, "python3", args...)
		labels := make([]string, len(session.nodes))
		for i, stream := range session.nodes {
			labels[i] = fmt.Sprintf("Window %d", i+1)
			for _, key := range []string{"title", "window_title", "application_name"} {
				if v, ok := stream.Properties[key]; ok {
					var name string
					if v.Store(&name) == nil && name != "" {
						labels[i] = name
						break
					}
				}
			}
		}
		encoded, _ := json.Marshal(labels)
		cmd.Env = append(os.Environ(), "GOSHOT_WINDOW_LABELS="+string(encoded))
		out, err := cmd.Output()
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("open window gallery: %w", err)
		}
		index, err := strconv.Atoi(strings.TrimSpace(string(out)))
		if err != nil || index < 0 || index >= len(paths) {
			return nil, ErrCancelled
		}
		path = paths[index]
		selectedIndex = index
	}
	data, err := readRegularFile(path, portalPNGMaxBytes)
	if err != nil {
		return nil, fmt.Errorf("read selected window: %w", err)
	}
	return &capturedWindow{data: data, logical: geometryByPath[path].logical(streamLogicalSize(session.nodes[selectedIndex]))}, nil
}

func successfulWindowFrames(paths []string, nodes []castStream, errs []error) ([]string, []castStream, error) {
	var goodPaths []string
	var goodNodes []castStream
	for i, path := range paths {
		if errs[i] == nil {
			goodPaths = append(goodPaths, path)
			goodNodes = append(goodNodes, nodes[i])
		}
	}
	if len(goodPaths) == 0 {
		return nil, nil, fmt.Errorf("no window snapshots available: %w", errors.Join(errs...))
	}
	return goodPaths, goodNodes, nil
}
