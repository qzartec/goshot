package main

import (
	"embed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	xdraw "golang.org/x/image/draw"
)

//go:embed assets/icons/*.png
var embeddedIcons embed.FS

var iconFiles = map[iconKind]string{
	icoPencil:      "pencil",
	icoLine:        "line",
	icoArrow:       "arrow",
	icoRect:        "rectangle",
	icoEllipse:     "ellipse",
	icoMarker:      "marker",
	icoText:        "text",
	icoPixelate:    "pixelate",
	icoUndo:        "undo",
	icoRedo:        "redo",
	icoCopy:        "copy",
	icoSave:        "save",
	icoCancel:      "cancel",
	icoSelection:   "selection",
	icoInvert:      "invert",
	icoCircleCount: "circle-counter",
	icoMove:        "move",
	icoPin:         "pin",
	icoPlus:        "plus",
	icoMinus:       "minus",
	icoPicker:      "picker",
	icoRotateLeft:  "rotate-left",
	icoRotateRight: "rotate-right",
	icoOpacityDec:  "opacity-minus",
	icoOpacityInc:  "opacity-plus",
	icoClose:       "close",
	icoVideo:       "video",
	icoOCR:         "ocr",
	icoSettings:    "settings",
}

type iconAsset struct {
	mu     sync.Mutex
	img    *image.RGBA
	badge  bool
	scaled map[int]*image.RGBA
}

func (a *iconAsset) at(diameter int) *image.RGBA {
	if diameter < 1 {
		diameter = 1
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.scaled == nil {
		a.scaled = map[int]*image.RGBA{}
	}
	if im := a.scaled[diameter]; im != nil {
		return im
	}
	im := image.NewRGBA(image.Rect(0, 0, diameter, diameter))
	xdraw.CatmullRom.Scale(im, im.Bounds(), a.img, a.img.Bounds(), draw.Src, nil)
	if len(a.scaled) >= 64 {
		clear(a.scaled)
	}
	a.scaled[diameter] = im
	return im
}

var (
	iconOnce sync.Once
	iconSet  map[iconKind]*iconAsset
)

func iconAssets() map[iconKind]*iconAsset {
	iconOnce.Do(func() {
		iconSet = loadIconFS(embeddedIcons, "assets/icons")
		dirs := iconDirs()
		for i := len(dirs) - 1; i >= 0; i-- {
			for kind, asset := range loadIconDir(dirs[i]) {
				iconSet[kind] = asset
			}
		}
	})
	return iconSet
}

func iconDirs() []string {
	var dirs []string
	if d := os.Getenv("GOSHOT_ICONS"); d != "" {
		dirs = append(dirs, d)
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".local", "share", "goshot", "icons"))
	}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Join(filepath.Dir(exe), "assets", "icons"))
	}
	return append(dirs, filepath.Join("assets", "icons"))
}

func loadIconDir(dir string) map[iconKind]*iconAsset {
	return loadIconFS(os.DirFS(dir), ".")
}

func loadIconFS(files fs.FS, dir string) map[iconKind]*iconAsset {
	set := map[iconKind]*iconAsset{}
	for kind, name := range iconFiles {
		f, err := files.Open(filepath.Join(dir, name+".png"))
		if err != nil {
			continue
		}
		img, err := png.Decode(f)
		_ = f.Close()
		if err != nil || img.Bounds().Empty() {
			continue
		}
		rgba := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
		draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
		set[kind] = &iconAsset{img: rgba, badge: isBadgeIcon(rgba)}
	}
	return set
}

func isBadgeIcon(img *image.RGBA) bool {
	b := img.Bounds()
	if b.Empty() {
		return false
	}
	step := b.Dx() / 32
	if step < 1 {
		step = 1
	}
	opaque, total := 0, 0
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			total++
			if img.Pix[img.PixOffset(x, y)+3] > 32 {
				opaque++
			}
		}
	}
	return total > 0 && opaque*100/total > 50
}

func drawBadge(dst *image.RGBA, a *iconAsset, r image.Rectangle) {
	if r.Dx() <= 0 || r.Dy() <= 0 {
		return
	}
	size := r.Dx()
	if r.Dy() < size {
		size = r.Dy()
	}
	im := a.at(size)
	dr := image.Rect(r.Min.X, r.Min.Y, r.Min.X+size, r.Min.Y+size)
	draw.Draw(dst, dr, im, image.Point{}, draw.Over)
}

func drawIconPNG(dst *image.RGBA, src *image.RGBA, cx, cy, size int, col color.RGBA) {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	w, h := size, size
	if sw > sh {
		h = size * sh / sw
	} else if sh > sw {
		w = size * sw / sh
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	tmp := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(tmp, tmp.Bounds(), src, src.Bounds(), draw.Src, nil)
	ox, oy := cx-w/2, cy-h/2
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			o := tmp.PixOffset(x, y)
			if a := tmp.Pix[o+3]; a != 0 {
				blendPixel(dst, ox+x, oy+y, color.RGBA{col.R, col.G, col.B, a})
			}
		}
	}
}
