package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	portalDest      = "org.freedesktop.portal.Desktop"
	portalPath      = dbus.ObjectPath("/org/freedesktop/portal/desktop")
	screenshotIface = "org.freedesktop.portal.Screenshot"
	requestIface    = "org.freedesktop.portal.Request"
)

var ErrPortalUnavailable = errors.New("XDG Desktop Portal is not available")

var ErrCancelled = errors.New("capture cancelled")

var ErrPortalFailed = errors.New("portal capture interface is not available")

type portal struct {
	conn   *dbus.Conn
	sender string
}

func openPortal() (*portal, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPortalUnavailable, err)
	}
	names := conn.Names()
	if len(names) == 0 {
		conn.Close()
		return nil, fmt.Errorf("%w: no unique name on the session bus", ErrPortalUnavailable)
	}
	p := &portal{conn: conn, sender: names[0]}

	return p, nil
}

func (p *portal) Close() { p.conn.Close() }

func (p *portal) Version() uint32 {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	obj := p.conn.Object(portalDest, portalPath)
	var v dbus.Variant
	if err := obj.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, screenshotIface, "version").Store(&v); err != nil {
		return 0
	}
	if u, ok := v.Value().(uint32); ok {
		return u
	}
	return 0
}

func (p *portal) Screenshot(ctx context.Context, interactive bool, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	token := "goshot" + randToken()
	handle := requestPath(p.sender, token)
	if handle == "" {
		return "", fmt.Errorf("%w: failed to compute the request path", ErrPortalUnavailable)
	}

	signals := make(chan *dbus.Signal, 8)
	p.conn.Signal(signals)
	defer p.conn.RemoveSignal(signals)

	matchOpts := []dbus.MatchOption{
		dbus.WithMatchSender(portalDest),
		dbus.WithMatchInterface(requestIface),
		dbus.WithMatchMember("Response"),
	}
	if err := p.conn.AddMatchSignal(matchOpts...); err != nil {
		return "", fmt.Errorf("failed to subscribe to the portal response: %w", err)
	}
	defer func() { _ = p.conn.RemoveMatchSignal(matchOpts...) }()

	options := map[string]dbus.Variant{
		"handle_token": dbus.MakeVariant(token),
		"interactive":  dbus.MakeVariant(interactive),
		"modal":        dbus.MakeVariant(interactive),
	}

	obj := p.conn.Object(portalDest, portalPath)
	var returned dbus.ObjectPath
	call := obj.CallWithContext(ctx, screenshotIface+".Screenshot", 0, "", options)
	if call.Err != nil {
		return "", portalCallError(call.Err)
	}
	if err := call.Store(&returned); err != nil {
		return "", fmt.Errorf("unexpected portal response: %w", err)
	}

	defer func() {
		if ctx.Err() != nil {
			closeCtx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			target := returned
			if target == "" {
				target = handle
			}
			_ = p.conn.Object(portalDest, target).CallWithContext(closeCtx, requestIface+".Close", 0).Err
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("portal did not respond within %s (request %s): %w", timeout, handle, ctx.Err())
		case sig, ok := <-signals:
			if !ok {
				return "", fmt.Errorf("%w: signal channel closed", ErrPortalUnavailable)
			}
			if sig.Path != handle && sig.Path != returned {
				continue
			}
			return parseResponse(sig)
		}
	}
}

func parseResponse(sig *dbus.Signal) (string, error) {
	if sig == nil || len(sig.Body) < 2 {
		return "", fmt.Errorf("invalid portal response")
	}
	code, validCode := sig.Body[0].(uint32)
	results, validResults := sig.Body[1].(map[string]dbus.Variant)
	if !validCode || !validResults {
		return "", fmt.Errorf("invalid portal response types")
	}
	switch code {
	case 0:
	case 1:
		return "", ErrCancelled
	case 2:
		return "", fmt.Errorf("%w (portal returned code 2)", ErrPortalFailed)
	default:
		return "", fmt.Errorf("portal returned error %d", code)
	}

	raw, ok := results["uri"]
	if !ok {
		return "", fmt.Errorf("the portal response has no uri field")
	}
	uri, _ := raw.Value().(string)
	path, err := fileURIToPath(uri)
	if err != nil {
		return "", err
	}
	if info, err := os.Lstat(path); err != nil {
		return "", fmt.Errorf("the portal returned an inaccessible file %q: %w", path, err)
	} else if !info.Mode().IsRegular() {
		return "", fmt.Errorf("portal screenshot is not a regular file: %s", path)
	}
	return path, nil
}

func portalCallError(err error) error {
	if dbusErr, ok := err.(dbus.Error); ok {
		switch dbusErr.Name {
		case "org.freedesktop.DBus.Error.ServiceUnknown",
			"org.freedesktop.DBus.Error.NameHasNoOwner":
			return fmt.Errorf("%w: service %s is not running", ErrPortalUnavailable, portalDest)
		case "org.freedesktop.portal.Error.Cancelled":
			return ErrCancelled
		}
		return fmt.Errorf("the portal rejected the request (%s): %v", dbusErr.Name, dbusErr.Body)
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return fmt.Errorf("the portal did not respond in time: %w", err)
	}
	return fmt.Errorf("portal call failed: %w", err)
}

func requestPath(sender, token string) dbus.ObjectPath {
	s := strings.TrimPrefix(sender, ":")
	s = strings.ReplaceAll(s, ".", "_")
	if s == "" || token == "" {
		return ""
	}
	return dbus.ObjectPath("/org/freedesktop/portal/desktop/request/" + s + "/" + token)
}

func fileURIToPath(uri string) (string, error) {
	u, err := url.Parse(uri)
	if err != nil {
		return "", fmt.Errorf("invalid URI %q: %w", uri, err)
	}
	if u.Scheme != "file" || (u.Host != "" && u.Host != "localhost") || !strings.HasPrefix(u.Path, "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("expected a file:// URI, got %q", uri)
	}
	return u.Path, nil
}

func randToken() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}
