package main

import (
	"fmt"
	"os"
	"sync"
	"time"
)

type modelFingerprint struct {
	size  int64
	mtime time.Time
	info  os.FileInfo
}

var modelHashCache = struct {
	sync.Mutex
	files map[string]modelFingerprint
}{files: make(map[string]modelFingerprint)}

func verifyOCRModelCached(dir, code string) error {
	path := ocrModelPath(dir, code)
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("model is not a regular file: %s", code)
	}
	modelHashCache.Lock()
	old, ok := modelHashCache.files[path]
	modelHashCache.Unlock()
	if ok && old.size == info.Size() && old.mtime.Equal(info.ModTime()) && os.SameFile(old.info, info) {
		return nil
	}
	verified, err := verifyOCRModelFileInfo(dir, code)
	modelHashCache.Lock()
	if err != nil {
		delete(modelHashCache.files, path)
		modelHashCache.Unlock()
		return err
	}
	modelHashCache.files[path] = modelFingerprint{verified.Size(), verified.ModTime(), verified}
	modelHashCache.Unlock()
	return nil
}

func evictOCRModelCache(path string) {
	modelHashCache.Lock()
	delete(modelHashCache.files, path)
	modelHashCache.Unlock()
}
