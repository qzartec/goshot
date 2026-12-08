package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/godbus/dbus/v5"
)

func doctorCmd(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	test := fs.Bool("test", false, "take a test screenshot of the whole screen")
	if err := fs.Parse(args); err != nil {
		return err
	}

	fmt.Println("goshot doctor")
	fmt.Printf("  version          : %s\n", version)
	fmt.Printf("  XDG_SESSION_TYPE : %s\n", envOr("XDG_SESSION_TYPE", "—"))
	fmt.Printf("  XDG_CURRENT_DESKTOP: %s\n", envOr("XDG_CURRENT_DESKTOP", "—"))
	fmt.Printf("  WAYLAND_DISPLAY  : %s\n", envOr("WAYLAND_DISPLAY", "—"))
	fmt.Printf("  DISPLAY          : %s\n", envOr("DISPLAY", "—"))

	ok := true

	fmt.Println("\nTools:")
	for _, tool := range [][]string{
		{"wl-copy", "Wayland clipboard"},
		{"xclip", "X11 clipboard"},
		{"xdg-open", "open files"},
		{"zenity", "save and color dialogs"},
		{"fc-list", "system font list"},
		{"python3", "recording and window gallery"},
		{"gst-launch-1.0", "window capture"},
		{"gst-inspect-1.0", "GStreamer plugin diagnostics"},
		{"pactl", "optional system audio"},
	} {
		if p, err := exec.LookPath(tool[0]); err == nil {
			fmt.Printf("✓ %-10s %s (%s)\n", tool[0], p, tool[1])
		} else {
			fmt.Printf("· %-10s missing (%s)\n", tool[0], tool[1])
		}
	}

	recordingDiagnostics(ctx)
	ocrDoctorDiagnostics()

	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		fmt.Printf("\n✗ D-Bus session bus is not available: %v\n", err)
		return fmt.Errorf("D-Bus is not available")
	}
	defer conn.Close()
	fmt.Println("\nD-Bus: connected")

	var owner string
	err = conn.BusObject().Call("org.freedesktop.DBus.GetNameOwner", 0, portalDest).Store(&owner)
	if err != nil {
		fmt.Printf("✗ %s is not running: %v\n", portalDest, err)
		ok = false
	} else {
		fmt.Printf("✓ %s (owner %s)\n", portalDest, owner)
		var v dbus.Variant
		if err := conn.Object(portalDest, portalPath).
			Call("org.freedesktop.DBus.Properties.Get", 0, screenshotIface, "version").Store(&v); err == nil {
			fmt.Printf("  Screenshot API version: %v\n", v.Value())
		} else {
			fmt.Printf("✗ interface %s is not available: %v\n", screenshotIface, err)
			ok = false
		}
	}

	for _, name := range []string{
		"org.freedesktop.impl.portal.desktop.gnome",
		"org.freedesktop.impl.portal.desktop.kde",
		"org.freedesktop.impl.portal.desktop.gtk",
	} {
		var implOwner string
		if err := conn.BusObject().Call("org.freedesktop.DBus.GetNameOwner", 0, name).Store(&implOwner); err == nil {
			fmt.Printf("✓ backend %s (%s)\n", name, implOwner)
		}
	}

	if *test {
		if !ok {
			return fmt.Errorf("portal is unavailable; test skipped")
		}
		fmt.Println("\nTaking a test screenshot of the whole screen...")
		p, err := openPortal()
		if err != nil {
			return err
		}
		defer p.Close()
		start := time.Now()
		path, err := p.Screenshot(ctx, false, 30*time.Second)
		if err != nil {
			return err
		}
		took := time.Since(start)
		var size int64
		if info, err := os.Stat(path); err == nil {
			size = info.Size()
		}
		fmt.Printf("✓ screenshot received in %s: %s (%d bytes)\n", took.Round(time.Millisecond), path, size)
		cleanupPortalFile(path)
	}

	fmt.Println()
	if ok {
		fmt.Println("Result: capture via XDG Desktop Portal is available.")
	} else {
		fmt.Println("Result: the portal is not ready — see the errors above.")
		return fmt.Errorf("diagnostics found problems")
	}
	return nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func recordingDiagnostics(ctx context.Context) {
	fmt.Println("\nRecording and window capture:")
	checkCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	output, err := exec.CommandContext(checkCtx, "python3", "-c", `import gi, cairo
gi.require_version('Gtk','3.0')
gi.require_version('Gst','1.0')
from gi.repository import Gtk, Gst`).CombinedOutput()
	cancel()
	if err != nil {
		fmt.Printf("· Python GTK/GStreamer bindings unavailable: %v %s\n", err, output)
	} else {
		fmt.Println("✓ Python PyGObject, GTK 3, GStreamer and cairo")
	}
	for _, group := range [][]string{
		{"pipewiresrc"}, {"videoconvert"}, {"videocrop"}, {"h264parse"}, {"mp4mux"}, {"fdsink"}, {"pngenc"}, {"filesink"},
		{"x264enc", "openh264enc", "vah264enc"},
		{"pulsesrc"}, {"audioconvert"}, {"audioresample"}, {"fdkaacenc", "avenc_aac", "voaacenc"},
	} {
		found := ""
		for _, plugin := range group {
			probeCtx, stop := context.WithTimeout(ctx, 2*time.Second)
			err := exec.CommandContext(probeCtx, "gst-inspect-1.0", plugin).Run()
			stop()
			if err == nil {
				found = plugin
				break
			}
		}
		if found == "" {
			fmt.Printf("· GStreamer plugin missing (one of %v)\n", group)
		} else {
			fmt.Printf("✓ GStreamer %s\n", found)
		}
	}
}
