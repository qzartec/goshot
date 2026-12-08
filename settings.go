package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type editorSettings struct {
	RecordingLimitSeconds *int       `json:"recording_limit_seconds,omitempty"`
	Palette               [7]string  `json:"palette,omitempty"`
	Color                 string     `json:"color"`
	CustomColor           string     `json:"custom_color,omitempty"`
	HasCustom             bool       `json:"has_custom,omitempty"`
	Thick                 int        `json:"thick"`
	TextSize              int        `json:"text_size"`
	NumberSize            int        `json:"number_size"`
	Font                  string     `json:"font,omitempty"`
	OCR                   *ocrConfig `json:"ocr,omitempty"`
}

func defaultEditorSettings() editorSettings {
	return editorSettings{
		Color:      "#ff453a",
		Thick:      3,
		TextSize:   20,
		NumberSize: 20,
		OCR:        defaultOCRConfig(),
	}
}

func settingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		home, herr := os.UserHomeDir()
		if herr != nil {
			return ""
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "goshot", "settings.json")
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func loadEditorSettings() editorSettings {
	s := defaultEditorSettings()
	path := settingsPath()
	if path == "" {
		return s
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	var got editorSettings
	if err := json.Unmarshal(data, &got); err != nil {
		return s
	}
	if got.Color != "" {
		s.Color = got.Color
	}
	if got.Thick != 0 {
		s.Thick = got.Thick
	}
	if got.TextSize != 0 {
		s.TextSize = got.TextSize
	}
	if got.NumberSize != 0 {
		s.NumberSize = got.NumberSize
	}
	if got.Font != "" {
		s.Font = got.Font
	}
	s.RecordingLimitSeconds = got.RecordingLimitSeconds
	s.Palette = got.Palette
	s.CustomColor = got.CustomColor
	s.HasCustom = got.HasCustom
	s.OCR = normalizeOCRConfig(got.OCR)
	s.Thick = clampInt(s.Thick, 2, 12)
	s.TextSize = clampInt(s.TextSize, 10, 64)
	s.NumberSize = clampInt(s.NumberSize, 10, 96)
	return s
}

func saveSettingsFileErr(s editorSettings) error {
	path := settingsPath()
	if path == "" {
		return fmt.Errorf("cannot determine the settings path")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".settings-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	return nil
}

func saveSettingsFile(s editorSettings) {
	_ = saveSettingsFileErr(s)
}

var (
	settingsMu       sync.Mutex
	settingsLastSave time.Time
)

func saveEditorSettings(s editorSettings, force bool) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	if !force && time.Since(settingsLastSave) < 250*time.Millisecond {
		return
	}
	settingsLastSave = time.Now()
	saveSettingsFile(s)
}

func saveEditorSettingsNow(s editorSettings) error {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	settingsLastSave = time.Now()
	return saveSettingsFileErr(s)
}

func (e *wlEditor) settings() editorSettings {
	s := editorSettings{
		RecordingLimitSeconds: e.recordingLimitSeconds,
		Color:                 fmt.Sprintf("#%02x%02x%02x", e.col.R, e.col.G, e.col.B),
		Thick:                 e.thick,
		TextSize:              e.textSizeOrDefault(),
		NumberSize:            e.numberSizeOrDefault(),
		Font:                  e.font,
		OCR:                   normalizeOCRConfig(e.ocrCfg),
	}
	for i, c := range e.swatches {
		if c.A != 0 {
			s.Palette[i] = colorHex(c)
		}
	}
	if e.hasCustom {
		s.HasCustom = true
		s.CustomColor = fmt.Sprintf("#%02x%02x%02x", e.customCol.R, e.customCol.G, e.customCol.B)
	}
	return s
}

func (e *wlEditor) persistSettings(force bool) {
	if !e.persist {
		return
	}
	saveEditorSettings(e.settings(), force)
}
