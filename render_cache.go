package main

import (
	"image"
	"image/color"
	"image/draw"
	"sync"
)

type circleMask struct {
	fill, ring []uint8
	diameter   int
}

var circleMasks = struct {
	sync.Mutex
	items map[[2]int]circleMask
}{items: map[[2]int]circleMask{}}

func cachedCircleMask(r, ringW int) circleMask {
	key := [2]int{r, ringW}
	circleMasks.Lock()
	defer circleMasks.Unlock()
	if mask, ok := circleMasks.items[key]; ok {
		return mask
	}
	diameter := max(1, 2*r+3)
	mask := circleMask{make([]uint8, diameter*diameter), make([]uint8, diameter*diameter), diameter}
	const ss = 3
	for y := -r - 1; y <= r+1; y++ {
		for x := -r - 1; x <= r+1; x++ {
			fill, ring := 0, 0
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					fx, fy := float64(x)+(float64(sx)+.5)/ss, float64(y)+(float64(sy)+.5)/ss
					d := fx*fx + fy*fy
					if d <= float64(r*r) {
						fill++
						if ringW > 0 && (ringW >= r || d >= float64((r-ringW)*(r-ringW))) {
							ring++
						}
					}
				}
			}
			i := (y+r+1)*diameter + x + r + 1
			mask.fill[i], mask.ring[i] = uint8(fill*255/(ss*ss)), uint8(ring*255/(ss*ss))
		}
	}
	if len(circleMasks.items) >= 256 {
		clear(circleMasks.items)
	}
	circleMasks.items[key] = mask
	return mask
}

type iconSpriteKey struct {
	kind iconKind
	size int
	col  color.RGBA
}

var iconSprites = struct {
	sync.Mutex
	items map[iconSpriteKey]*image.RGBA
}{items: map[iconSpriteKey]*image.RGBA{}}

func drawIcon(dst *image.RGBA, kind iconKind, cx, cy, size int, col color.RGBA) {
	if size <= 0 {
		return
	}
	key := iconSpriteKey{kind, size, col}
	iconSprites.Lock()
	sprite := iconSprites.items[key]
	if sprite == nil {
		sprite = image.NewRGBA(image.Rect(0, 0, size, size))
		drawIconUncached(sprite, kind, size/2, size/2, size, col)
		if len(iconSprites.items) >= 512 {
			clear(iconSprites.items)
		}
		iconSprites.items[key] = sprite
	}
	iconSprites.Unlock()
	rect := sprite.Bounds().Add(image.Pt(cx-size/2, cy-size/2))
	draw.Draw(dst, rect, sprite, image.Point{}, draw.Over)
}
