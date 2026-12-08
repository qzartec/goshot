package main

import (
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"io"
	"os"
	"path/filepath"
)

func flockRetry(fd int, how int) error {
	for {
		err := unix.Flock(fd, how)
		if !errors.Is(err, unix.EINTR) {
			return err
		}
	}
}

const portalPNGMaxBytes int64 = 512 << 20

func readPortalPNG(path string) ([]byte, error) { return readRegularFile(path, portalPNGMaxBytes) }
func readRegularFile(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file: %s", path)
	}
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file: %s", path)
	}
	if info.Size() > limit {
		return nil, fmt.Errorf("file exceeds %d bytes", limit)
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file exceeds %d bytes", limit)
	}
	return data, nil
}
func regularDestination(path string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("destination is not a regular file: %s", path)
	}
	return nil
}
func atomicSavePNG(path string, data []byte) error {
	return atomicSavePNGWithWriter(path, data, func(f *os.File, data []byte) error { _, err := f.Write(data); return err })
}
func atomicSavePNGWithWriter(path string, data []byte, write func(*os.File, []byte) error) error {
	if err := regularDestination(path); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".goshot-save-*.png")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	writeErr := write(f, data)
	syncErr := f.Sync()
	closeErr := f.Close()
	for _, err := range []error{writeErr, syncErr, closeErr} {
		if err != nil {
			return err
		}
	}
	if err := regularDestination(path); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
