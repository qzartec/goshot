package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const defaultRecordingLimitSeconds = 30 * 60

var recordTarget *Monitor
var recordSource uint32 = 1
var recordCrop = [4]float64{0, 0, 1, 1}

var errChooseWindow = errors.New("window selection requested")
var errRecordVideo = errors.New("video recording requested")

//go:embed helpers/recording_geometry.py
var recordingGeometryScript string

//go:embed helpers/recording_controls.py
var recordingControlsScript string

//go:embed helpers/video_region.py
var videoRegionScript string

//go:embed helpers/recorder.py
var recorderBodyScript string

var recorderScript = videoRegionScript + "\n" + recorderBodyScript

func recordVideo(ctx context.Context) error {
	recordLease, sessionErr := acquireSession(ctx, "record", nil)
	if sessionErr != nil {
		return sessionErr
	}
	defer recordLease.Close()
	suggested := filepath.Join(userMediaDir("VIDEOS", "Videos"), "goshot-"+time.Now().Format("20060102-150405")+".mp4")
	path := suggested
	var err error
	dialog := zenityAvailable()
	if dialog {
		output, dialogErr := exec.CommandContext(ctx, "zenity", "--file-selection", "--save", "--confirm-overwrite", "--title=Save recording", "--file-filter=MP4 files | *.mp4", "--filename="+suggested).Output()
		if dialogErr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if ee, ok := dialogErr.(*exec.ExitError); ok && ee.ExitCode() == 1 {
				return ErrCancelled
			}
			return fmt.Errorf("open recording save dialog: %w", dialogErr)
		}
		path = strings.TrimSpace(string(output))
	}
	selectedPath := path
	if path == "" {
		return ErrCancelled
	}
	if !strings.EqualFold(filepath.Ext(path), ".mp4") {
		path += ".mp4"
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve recording path: %w", err)
	}
	replaceExisting := false
	if info, statErr := os.Stat(path); dialog && statErr == nil {
		if info.IsDir() {
			return fmt.Errorf("recording path is a directory: %s", path)
		}
		replaceExisting = true
		if !strings.EqualFold(filepath.Ext(selectedPath), ".mp4") {
			if err := exec.CommandContext(ctx, "zenity", "--question", "--title=Replace recording", "--no-markup", "--text=Replace existing recording?\n"+path).Run(); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 {
					return ErrCancelled
				}
				return fmt.Errorf("confirm recording replacement: %w", err)
			}
		}
	} else if dialog && !os.IsNotExist(statErr) {
		return fmt.Errorf("check recording path: %w", statErr)
	}

	pactlCtx, cancelPactl := context.WithTimeout(ctx, 2*time.Second)
	sink, err := exec.CommandContext(pactlCtx, "pactl", "get-default-sink").Output()
	cancelPactl()
	audio := ""
	if err != nil {
		fmt.Fprintf(os.Stderr, "goshot: warning: system audio is unavailable; recording without audio: %v\n", err)
	} else if name := strings.TrimSpace(string(sink)); name != "" {
		audio = name + ".monitor"
	}
	session, err := openCast(ctx, recordSource)
	if err != nil {
		return err
	}
	defer session.close()
	crop, matched := validatedRecordCrop(recordCrop, recordTarget, session.nodes[0])
	if err := confirmRecordingCrop(ctx, matched, func() error {
		if !zenityAvailable() {
			return fmt.Errorf("cannot confirm full-source recording: zenity not found")
		}
		if err := exec.CommandContext(ctx, "zenity", "--question", "--title=Record the whole source?", "--text=The selected source does not match the editor. Record the whole source?", "--no-markup").Run(); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return ErrCancelled
		}
		return nil
	}); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create recording directory: %w", err)
	}
	var file *os.File
	if dialog {
		file, err = createRecordingFile(path, replaceExisting)
	} else {
		file, err = createUniqueRecordingFile(path)
		if err == nil {
			path = file.Name()
		}
	}
	if err != nil {
		return fmt.Errorf("create recording file: %w", err)
	}
	defer file.Close()
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(file.Name())
		}
	}()
	cmd := exec.CommandContext(ctx, "python3", "-c", recordingGeometryScript+"\n"+recordingControlsScript+"\n"+recorderScript, file.Name(), strconv.FormatUint(uint64(session.node), 10), audio)
	limit := defaultRecordingLimitSeconds
	if st := loadEditorSettings(); st.RecordingLimitSeconds != nil {
		limit = max(0, *st.RecordingLimitSeconds)
	}
	cmd.Env = append(os.Environ(), "GOSHOT_RECORD_LIMIT="+strconv.Itoa(limit), "GOSHOT_RECORD_FINAL_PATH="+path)
	for _, fraction := range crop {
		cmd.Args = append(cmd.Args, strconv.FormatFloat(fraction, 'f', 8, 64))
	}
	position := struct{ X, Y int32 }{}
	if v, ok := session.nodes[0].Properties["position"]; ok {
		_ = v.Store(&position)
	}
	isMonitor := true
	if v, ok := session.nodes[0].Properties["source_type"]; ok {
		var kind uint32
		if v.Store(&kind) == nil {
			isMonitor = kind == 1
		}
	}
	cmd.Args = append(cmd.Args, strconv.Itoa(int(position.X)), strconv.Itoa(int(position.Y)), strconv.FormatBool(isMonitor))
	if isMonitor {
		if monitors, err := listMonitors(); err == nil {
			for _, monitor := range monitors {
				if monitor.X == position.X && monitor.Y == position.Y {
					cmd.Args = append(cmd.Args, monitor.Connector)
					break
				}
			}
		}
	}
	cmd.ExtraFiles = []*os.File{session.remote, file}
	if err := runRecordingCommand(ctx, cmd, func() {
		if editor, ok := ctx.Value(captureSessionKey{}).(*captureSession); ok {
			editor.Close()
		}
	}); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync recording: %w", err)
	}
	if file.Name() != path {
		if _, statErr := os.Lstat(file.Name()); !os.IsNotExist(statErr) {
			if err := regularDestination(path); err != nil {
				return fmt.Errorf("publish recording: %w", err)
			}
			if err := os.Rename(file.Name(), path); err != nil {
				return fmt.Errorf("publish recording: %w", err)
			}
		}
	}
	committed = true
	fmt.Println(path)
	return ctx.Err()
}

func createRecordingFile(path string, replace bool) (*os.File, error) {
	if replace {
		info, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("recording path is not a regular file: %s", path)
		}
		return os.CreateTemp(filepath.Dir(path), ".goshot-record-*.mp4")
	}
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
}

func createUniqueRecordingFile(path string) (*os.File, error) {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for i := 1; ; i++ {
		candidate := path
		if i > 1 {
			candidate = fmt.Sprintf("%s-%d%s", base, i, ext)
		}
		f, err := createRecordingFile(candidate, false)
		if !os.IsExist(err) {
			return f, err
		}
	}
}

func validatedRecordCrop(crop [4]float64, target *Monitor, stream castStream) ([4]float64, bool) {
	full := [4]float64{0, 0, 1, 1}
	if crop == full {
		return crop, true
	}
	var pos struct{ X, Y int32 }
	var kind uint32
	p, pok := stream.Properties["position"]
	k, kok := stream.Properties["source_type"]
	if target == nil || !pok || !kok || p.Store(&pos) != nil || k.Store(&kind) != nil || kind != 1 ||
		pos.X != target.X || pos.Y != target.Y || streamLogicalSize(stream) != image.Pt(int(target.LogicalW()), int(target.LogicalH())) {
		return full, false
	}
	return crop, true
}

func confirmRecordingCrop(ctx context.Context, matched bool, confirm func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if matched {
		return nil
	}
	return confirm()
}

func runRecordingCommand(ctx context.Context, cmd *exec.Cmd, onReady func()) error {
	read, write, err := os.Pipe()
	if err != nil {
		return err
	}
	defer read.Close()
	cmd.ExtraFiles = append(cmd.ExtraFiles, write)
	var started atomic.Bool
	cmd.Cancel = func() error {
		if started.Load() {
			return cmd.Process.Signal(syscall.SIGINT)
		}
		return cmd.Process.Kill()
	}
	cmd.WaitDelay = 35 * time.Second
	output := &limitedBuffer{limit: 256 << 10}
	cmd.Stdout = output
	cmd.Stderr = output
	if err := cmd.Start(); err != nil {
		write.Close()
		return err
	}
	write.Close()
	readyDone := make(chan struct{})
	go func() {
		defer close(readyDone)
		var signal [1]byte
		if n, _ := read.Read(signal[:]); n == 1 && signal[0] == '1' {
			started.Store(true)
			onReady()
		}
	}()
	err = cmd.Wait()
	read.Close()
	<-readyDone
	if err == nil && !started.Load() {
		return fmt.Errorf("recording stopped before the first video frame")
	}
	if err != nil && started.Load() && cmd.ProcessState != nil && cmd.ProcessState.Success() {
		return nil
	}
	if ctx.Err() != nil && err != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("record video: %w: %s", err, output.String())
	}
	return nil
}

type limitedBuffer struct {
	mu        sync.Mutex
	limit     int
	buf       strings.Builder
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rem := b.limit - b.buf.Len()
	if rem > 0 {
		if len(p) > rem {
			b.buf.Write(p[:rem])
			b.truncated = true
		} else {
			b.buf.Write(p)
		}
	} else if len(p) > 0 {
		b.truncated = true
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.truncated {
		return b.buf.String() + "\n... (output truncated)"
	}
	return b.buf.String()
}
