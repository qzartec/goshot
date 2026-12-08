package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type captureOptionsKey struct{}

func capture(ctx context.Context, region bool, o options) error {
	ctx = context.WithValue(ctx, captureOptionsKey{}, o)
	recordSource = 1
	recordTarget = nil
	recordCrop = [4]float64{0, 0, 1, 1}
	if region && o.monitor > 0 {
		return fmt.Errorf("region selection already spans all monitors; use `goshot full -m %d` for a single monitor", o.monitor)
	}
	if err := captureDelay(ctx, o.delay); err != nil {
		return err
	}

	p, err := openPortal()
	if err != nil {
		return friendlyPortalError(err)
	}

	path, err := p.Screenshot(ctx, false, time.Duration(o.timeout)*time.Second)
	p.Close()
	if err != nil {
		if errors.Is(err, ErrCancelled) {
			return err
		}
		return friendlyPortalError(err)
	}
	cleaned := false
	cleanupOnce := func() {
		if !o.keep && !cleaned {
			cleaned = true
			cleanupPortalFile(path)
		}
	}
	defer cleanupOnce()

	data, err := readPortalPNG(path)
	if err != nil {
		return fmt.Errorf("failed to read screenshot: %w", err)
	}
	cleanupOnce()
	if _, err := png.DecodeConfig(bytes.NewReader(data)); err != nil {
		return fmt.Errorf("portal returned a non-PNG file: %w", err)
	}

	outData := data
	action := ActionSave
	if region {
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return fmt.Errorf("failed to decode screenshot: %w", err)
		}
		data = nil
		outData = nil

		var (
			area []byte
		)
		pick, perr := pickMonitor(ctx, img)
		if perr != nil && !errors.Is(perr, errChooseWindow) {
			if errors.Is(perr, ErrCancelled) || errors.Is(perr, context.Canceled) {
				return perr
			}
			ctx = withMonitorPickerWarning(ctx, perr)
		}
		if errors.Is(perr, errChooseWindow) {
			img = nil
			err = errChooseWindow
		} else if pick != nil {
			img = nil
			pickedImg, pickedGeom := pick.img, pick.geom
			pick = nil
			area, action, err = editImageOnMonitor(ctx, pickedImg, pickedGeom)
			pickedImg = nil
		} else {
			area, action, err = editImage(ctx, img)
			img = nil
		}
		for errors.Is(err, errChooseWindow) {
			var window *capturedWindow
			window, err = captureWindowResult(ctx)
			if err != nil {
				break
			}
			var selected image.Image
			selected, err = png.Decode(bytes.NewReader(window.data))
			logical := window.logical
			window = nil
			if err != nil {
				break
			}
			recordSource = 2
			recordCrop = [4]float64{0, 0, 1, 1}
			area, action, err = editCapturedWindow(ctx, selected, logical)
			selected = nil
		}
		if errors.Is(err, errRecordVideo) {
			return recordVideo(ctx)
		}
		if err != nil {
			if errors.Is(err, ErrCancelled) || errors.Is(err, context.Canceled) {
				return err
			}
			return err
		}
		outData = area
		if action == ActionExternal {
			return nil
		}
	}
	if o.monitor > 0 {
		monitors, err := listMonitors()
		if err != nil {
			return fmt.Errorf("failed to get monitor layout: %w", err)
		}
		if o.monitor > len(monitors) {
			return fmt.Errorf("monitor %d not found: %d available (see `goshot monitors`)", o.monitor, len(monitors))
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return fmt.Errorf("failed to decode screenshot: %w", err)
		}
		cropped := cropToMonitor(img, monitors[o.monitor-1], layoutOf(monitors))
		m := monitors[o.monitor-1]
		if b := cropped.Bounds(); b.Dx() != int(m.W) || b.Dy() != int(m.H) {
			cropped = cropOrScale(cropped, int(m.W), int(m.H))
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, cropped); err != nil {
			return fmt.Errorf("failed to encode region: %w", err)
		}
		outData = buf.Bytes()
	}

	return finishEditorCapture(ctx, outData, o, "", action)
}

func captureDelay(ctx context.Context, seconds int) error {
	if seconds <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(time.Duration(seconds) * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func finishEditorCapture(ctx context.Context, data []byte, o options, saved string, action editAction) error {
	if action == ActionCopy && o.output == "" {
		if err := copyPNG(ctx, data); err != nil {
			return fmt.Errorf("copy screenshot: %w", err)
		}
		return nil
	}
	if action == ActionCopy {
		o.clipboard = true
	}
	return finishCapture(ctx, data, o, saved)
}

func finishCapture(ctx context.Context, data []byte, o options, saved string) error {
	if saved == "" && o.output == "" && !o.clipboard {
		return fmt.Errorf("specify --output or enable the clipboard")
	}
	var err error
	if saved == "" && o.output != "" {
		saved, err = writeResult(data, o)
		if err != nil {
			return err
		}
	} else if o.output == "-" {
		if _, err := os.Stdout.Write(data); err != nil {
			return err
		}
	}
	if o.clipboard {
		if err := copyPNG(ctx, data); err != nil {
			if saved == "" && o.output != "-" {
				return fmt.Errorf("copy screenshot: %w", err)
			}
			fmt.Fprintf(os.Stderr, "goshot: warning: clipboard: %v\n", err)
		}
	}
	if o.open && saved != "" {
		if err := openCaptureViewer(saved); err != nil {
			fmt.Fprintf(os.Stderr, "goshot: warning: xdg-open: %v\n", err)
		}
	}
	if !o.quiet && o.output != "-" && saved != "" {
		fmt.Println(saved)
	}
	return nil
}

func friendlyPortalError(err error) error {
	if errors.Is(err, ErrPortalUnavailable) {
		return fmt.Errorf(`%w

What to check:
  • xdg-desktop-portal and a backend are installed (GNOME: xdg-desktop-portal-gnome);
  • it is running: systemctl --user status xdg-desktop-portal;
  • the interface is available: busctl --user introspect org.freedesktop.portal.Desktop /org/freedesktop/portal/desktop org.freedesktop.portal.Screenshot
Detailed diagnostics: goshot doctor`, err)
	}
	if strings.Contains(err.Error(), "no such file") {
		return fmt.Errorf("%w\n\nThe portal returned a path, but the file is missing: the screenshot may have been deleted or the portal failed to save it", err)
	}
	return err
}

func writeResult(data []byte, o options) (string, error) {
	if o.output == "-" {
		_, err := os.Stdout.Write(data)
		return "", err
	}

	path := o.output
	if path == "" {
		path = filepath.Join(picturesDir(), defaultName())
	} else {
		path = expandHome(path)
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			path = filepath.Join(path, defaultName())
		}
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", fmt.Errorf("failed to create directory: %w", err)
	}
	path, err := writeUniqueFile(path, data)
	if err != nil {
		return "", fmt.Errorf("failed to save %s: %w", path, err)
	}
	if !o.quiet {
		fmt.Fprintf(os.Stderr, "goshot: saved %s (%s)\n", path, humanBytes(len(data)))
	}
	return path, nil
}

func defaultName() string {
	return "goshot-" + time.Now().Format("20060102-150405") + ".png"
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	return p
}

func picturesDir() string { return userMediaDir("PICTURES", "Pictures") }

func userMediaDir(kind, fallback string) string {
	home, _ := os.UserHomeDir()
	configDir, err := os.UserConfigDir()
	if err != nil {
		configDir = filepath.Join(home, ".config")
	}
	if data, err := os.ReadFile(filepath.Join(configDir, "user-dirs.dirs")); err == nil {
		re := regexp.MustCompile(`(?m)^XDG_` + kind + `_DIR="?([^"\n]+)"?`)
		if m := re.FindSubmatch(data); m != nil {
			dir := strings.ReplaceAll(string(m[1]), "${HOME}", home)
			dir = strings.ReplaceAll(dir, "$HOME", home)
			if filepath.IsAbs(dir) {
				return filepath.Clean(dir)
			}
		}
	}
	return filepath.Join(home, fallback)
}

var portalTmpRe = regexp.MustCompile(`^Screenshot(-\d+)?\.png$`)

func cleanupPortalFile(path string) {
	if filepath.Dir(path) != picturesDir() || !portalTmpRe.MatchString(filepath.Base(path)) {
		return
	}
	_ = os.Remove(path)
}

func humanBytes(n int) string {
	const k = 1024
	switch {
	case n < k:
		return fmt.Sprintf("%d B", n)
	case n < k*k:
		return fmt.Sprintf("%.1f KiB", float64(n)/k)
	default:
		return fmt.Sprintf("%.1f MiB", float64(n)/(k*k))
	}
}

func copyPNG(ctx context.Context, data []byte) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	type candidate struct {
		bin  string
		args []string
	}
	candidates := []candidate{
		{"wl-copy", []string{"--type", "image/png"}},
		{"wl-copy", nil},
		{"xclip", []string{"-selection", "clipboard", "-t", "image/png"}},
	}
	var devNull *os.File
	if f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0); err == nil {
		devNull = f
		defer devNull.Close()
	}
	var lastErr error
	for _, c := range candidates {
		bin, err := exec.LookPath(c.bin)
		if err != nil {
			continue
		}
		cmd := exec.CommandContext(ctx, bin, c.args...)
		cmd.Stdin = bytes.NewReader(data)
		cmd.Stdout = devNull
		cmd.Stderr = devNull
		cmd.WaitDelay = 2 * time.Second
		if err := cmd.Run(); err != nil {
			lastErr = fmt.Errorf("%s: %w", c.bin, err)
			continue
		}
		return nil
	}
	if lastErr != nil {
		return lastErr
	}
	return errors.New("wl-copy or xclip not found (install wl-clipboard/xclip)")
}

func writeUniqueFile(path string, data []byte) (string, error) {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for i := 1; ; i++ {
		candidate := path
		if i > 1 {
			candidate = fmt.Sprintf("%s-%d%s", base, i, ext)
		}
		f, err := os.OpenFile(candidate, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, writeErr := f.Write(data)
		closeErr := f.Close()
		if err := errors.Join(writeErr, closeErr); err != nil {
			_ = os.Remove(candidate)
			return "", err
		}
		return candidate, nil
	}
}

type editorCopyExport struct {
	saved     string
	hash      [32]byte
	written   bool
	announced bool
}

func (x *editorCopyExport) copy(ctx context.Context, data []byte) error {
	opts, _ := ctx.Value(captureOptionsKey{}).(options)
	hash := sha256.Sum256(data)
	if opts.output != "" && opts.output != "-" {
		if !x.written {
			saved, err := writeResult(data, opts)
			if err != nil {
				return err
			}
			x.saved, x.hash, x.written = saved, hash, true
		} else if hash != x.hash {
			if err := atomicSavePNG(x.saved, data); err != nil {
				return err
			}
			x.hash = hash
		}
	}
	if err := copyPNG(ctx, data); err != nil {
		return err
	}
	if opts.output == "-" && !x.written {
		if _, err := os.Stdout.Write(data); err != nil {
			return err
		}
		x.written = true
		x.hash = hash
	}
	if x.saved != "" && !x.announced {
		x.announced = true
		if opts.open {
			if err := openCaptureViewer(x.saved); err != nil {
				fmt.Fprintf(os.Stderr, "goshot: warning: xdg-open: %v\n", err)
			}
		}
		if !opts.quiet {
			fmt.Println(x.saved)
		}
	}
	return nil
}

func withMonitorPickerWarning(ctx context.Context, err error) context.Context {
	fmt.Fprintf(os.Stderr, "goshot: monitor picker: %v\n", err)
	return context.WithValue(ctx, captureWarningKey{}, "Monitor selection failed: "+err.Error())
}

func openCaptureViewer(path string) error {
	bin, err := exec.LookPath("xdg-open")
	if err != nil {
		return err
	}
	cmd := exec.Command(bin, path)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		if err := cmd.Wait(); err != nil {
			fmt.Fprintf(os.Stderr, "goshot: warning: xdg-open: %v\n", err)
		}
	}()
	return nil
}
