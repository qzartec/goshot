package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:]); err != nil {
		os.Exit(printRunError(os.Stderr, err))
	}
}

func run(ctx context.Context, args []string) error {
	cmd := "region"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}

	switch cmd {
	case "region", "area", "select", "gui":
		return captureCmd(ctx, true, args)
	case "record", "video":
		if len(args) != 0 {
			return fmt.Errorf("record does not accept arguments")
		}
		recordSource = 3
		recordCrop = [4]float64{0, 0, 1, 1}
		return recordVideo(ctx)
	case "window":
		opts, err := parseCaptureFlags(false, args)
		if err != nil {
			return err
		}
		if opts.raw && opts.output == "" && !opts.clipboard {
			return fmt.Errorf("specify --output or enable the clipboard")
		}
		if opts.monitor != 0 {
			return fmt.Errorf("--monitor is only supported by full capture")
		}
		ctx, closeSession, err := beginCaptureSession(ctx)
		if err != nil {
			return err
		}
		defer closeSession()
		ctx = context.WithValue(ctx, captureOptionsKey{}, opts)
		if err := captureDelay(ctx, opts.delay); err != nil {
			return err
		}
		window, err := captureWindowResult(ctx)
		if err != nil {
			return captureSessionResult(ctx, err)
		}
		return captureSessionResult(ctx, finishWindowCapture(ctx, window, opts, editCapturedWindow))
	case "full", "screen":
		return captureCmd(ctx, false, args)
	case "pin":
		return pinCmd(ctx, args)
	case "doctor", "check":
		return doctorCmd(ctx, args)
	case "monitors", "displays":
		return monitorsCmd(args)
	case "version":
		fmt.Println("goshot", version)
		return nil
	case "help":
		usage()
		return nil
	default:
		return fmt.Errorf("unknown command %q (see goshot help)", cmd)
	}
}

func usage() {
	fmt.Fprintf(os.Stdout, `goshot %s — screenshots for Wayland (GNOME/KDE)

Usage:
  goshot [command] [flags]

Commands:
  region   select a monitor (if several) and an area in the built-in editor (default)
  window   select an application window and open it in the editor
  record   record a window or monitor to MP4
  full     whole screen (all monitors in one frame)
  pin      open a PNG in a floating Pin window (right-click for menu)
  monitors show the monitor layout
  doctor   diagnostics: portal, clipboard, desktop
  version  print version
  help     this help

Flags:
  -m, --monitor N     for full: crop to monitor N (see goshot monitors)
  -o, --output PATH   where to save the PNG (Save defaults to ~/Pictures/goshot-*.png);
                      a directory is accepted; "-" writes PNG to stdout
  -c, --clipboard     copy to the clipboard (default true)
      --raw           for window: skip the editor (use -o to save)
      --keep          keep the portal temp file (~/Pictures/Screenshot-N.png)
      --open          open the result in the default viewer
  -d, --delay SEC     delay before capture
  -t, --timeout SEC   how long to wait for the portal (region: 300, full: 60)
  -q, --quiet         do not print the saved path

Examples:
  goshot                       # select an area; Copy or Save
  goshot full                  # all monitors in one frame
  goshot full -m 2             # only the second monitor
  goshot full -o ~/shot.png    # whole screen to a file
  goshot pin ~/shot.png        # pin the image above other windows
  goshot region -o - | wl-copy # PNG to stdout
`, version)
}

type options struct {
	output    string
	monitor   int
	clipboard bool
	keep      bool
	open      bool
	delay     int
	timeout   int
	quiet     bool
	raw       bool
}

func captureCmd(ctx context.Context, region bool, args []string) error {
	opts, err := parseCaptureFlags(region, args)
	if err != nil {
		return err
	}
	if !region && opts.output == "" && !opts.clipboard {
		return fmt.Errorf("specify --output or enable the clipboard")
	}
	ctx, closeSession, err := beginCaptureSession(ctx)
	if err != nil {
		return err
	}
	defer closeSession()
	return captureSessionResult(ctx, capture(ctx, region, opts))
}

func parseCaptureFlags(region bool, args []string) (options, error) {
	var o options
	fs := flag.NewFlagSet("goshot", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	fs.StringVar(&o.output, "o", "", "output path")
	fs.StringVar(&o.output, "output", "", "output path")
	fs.IntVar(&o.monitor, "m", 0, "monitor number")
	fs.IntVar(&o.monitor, "monitor", 0, "monitor number")
	fs.BoolVar(&o.clipboard, "c", true, "copy to clipboard")
	fs.BoolVar(&o.clipboard, "clipboard", true, "copy to clipboard")
	fs.BoolVar(&o.keep, "keep", false, "keep portal temp file")
	fs.BoolVar(&o.open, "open", false, "open result")
	fs.IntVar(&o.delay, "d", 0, "delay seconds")
	fs.IntVar(&o.delay, "delay", 0, "delay seconds")
	defTimeout := 300
	if !region {
		defTimeout = 60
	}
	fs.IntVar(&o.timeout, "t", defTimeout, "timeout seconds")
	fs.IntVar(&o.timeout, "timeout", defTimeout, "timeout seconds")
	fs.BoolVar(&o.raw, "raw", false, "capture without editor")
	fs.BoolVar(&o.quiet, "q", false, "quiet")
	fs.BoolVar(&o.quiet, "quiet", false, "quiet")

	args = normalizeArgs(args)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	if o.delay < 0 || o.timeout <= 0 || o.monitor < 0 {
		return o, fmt.Errorf("delay and monitor must be non-negative; timeout must be positive")
	}
	return o, nil
}

func normalizeArgs(args []string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		switch a {
		case "--no-clipboard", "--no-c", "-no-clipboard":
			out = append(out, "--clipboard=false")
		default:
			out = append(out, a)
		}
	}
	return out
}

func printRunError(dst io.Writer, err error) int {
	if errors.Is(err, context.Canceled) {
		fmt.Fprintln(dst, "goshot: cancelled")
		return 130
	}
	fmt.Fprintln(dst, "goshot:", err)
	return 1
}
func finishWindowCapture(ctx context.Context, window *capturedWindow, opts options, edit func(context.Context, image.Image, ...image.Point) ([]byte, editAction, error)) error {
	if _, err := png.DecodeConfig(bytes.NewReader(window.data)); err != nil {
		return fmt.Errorf("decode captured window: %w", err)
	}
	if opts.raw {
		return finishCapture(ctx, window.data, opts, "")
	}
	img, err := png.Decode(bytes.NewReader(window.data))
	if err != nil {
		return err
	}
	ctx = context.WithValue(ctx, captureOptionsKey{}, opts)
	recordSource = 2
	recordTarget = nil
	recordCrop = [4]float64{0, 0, 1, 1}
	data, action, err := edit(ctx, img, window.logical)
	if err != nil {
		return err
	}
	if action == ActionExternal {
		return nil
	}
	return finishEditorCapture(ctx, data, opts, "", action)
}
