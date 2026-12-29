package main

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"

	"github.com/Lucent-Snow/Komorebi/assets"
	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp"
)

var markArt = ui.MustParseSVG(assets.Mark)
var skyArt = ui.MustParseSVG(assets.Sky)
var nightArt = ui.MustParseSVG(assets.Night)

const (
	posterSide  = 900 // 600×900 covers the grid, detail and tilted poster at 2×.
	bannerSide  = 2560
	imageBudget = 64 << 20
	imageFrames = 4
)

type photo struct {
	bitmap          *ui.Bitmap
	tick, releaseAt uint64
	wide            bool // Also true for an unscaled original, reusable as a banner.
	compressed      bool
	bytes           int
}

func readPhoto(path string, wide bool) *photo {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() >= 24<<20 {
		return &photo{}
	}
	f, err := os.Open(path)
	if err != nil {
		return &photo{}
	}
	defer f.Close()
	data := make([]byte, info.Size())
	if _, err := io.ReadFull(f, data); err != nil {
		return &photo{}
	}
	s, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || s.Width <= 0 || s.Height <= 0 || s.Width > 16_000_000/s.Height {
		return &photo{}
	}

	side := posterSide
	if wide {
		side = bannerSide
	} else if s.Width > s.Height {
		side = 1152 // A landscape cover needs extra height for the portrait crop.
	}
	scaled := max(s.Width, s.Height) > side
	p := &photo{wide: wide || !scaled}
	// MyGo retains only pixels for scaled images. For small, efficiently
	// compressed originals, let Metal keep the texture and release CPU pixels.
	if scaled || len(data) >= 4*s.Width*s.Height {
		if scaled && format == "jpeg" {
			p.bitmap = jpegThumbnail(data, s, side)
		}
		if p.bitmap == nil {
			p.bitmap, _ = ui.DecodeBitmapScaled(data, side)
		}
	} else {
		p.bitmap, _ = ui.DecodeBitmap(data)
		p.compressed = true
		p.bytes = len(data)
	}
	if p.bitmap == nil {
		return &photo{}
	}
	w, h := p.bitmap.Size()
	p.bytes += 4 * w * h
	return p
}

type artworkWindow interface {
	IsDestroyed() bool
	Update(func())
}

// File selection needs an immediate validation result, as do offscreen renders.
func (a *App) bitmap(path string) *ui.Bitmap {
	return a.requestImage(path, false, nil)
}

func (a *App) requestImage(path string, wide bool, win artworkWindow) *ui.Bitmap {
	if path == "" {
		return nil
	}
	p := a.images[path]
	if p != nil {
		p.tick = a.stamp
		if p.bitmap == nil || !wide || p.wide {
			return p.bitmap
		}
	}
	if win == nil {
		p = readPhoto(path, wide)
		p.tick, p.releaseAt = a.stamp, a.stamp+1
		a.images[path] = p
		return p.bitmap
	}

	// Decode at most one original at a time. Each completion redraws the
	// current viewport, so a fast scroll cannot build a queue of obsolete work.
	if !a.loadingImage && !win.IsDestroyed() {
		if p == nil {
			p = &photo{tick: a.stamp}
			a.images[path] = p
		}
		a.loadingImage = true
		go func() {
			result := readPhoto(path, wide)
			if win.IsDestroyed() {
				return
			}
			win.Update(func() {
				a.loadingImage = false
				if win.IsDestroyed() || a.images[path] != p {
					return // Evicted or explicitly reselected during decode.
				}
				// The next view starts with trimImages, before the first draw.
				result.tick, result.releaseAt = p.tick, a.stamp+2
				a.images[path] = result
			})
		}()
	}
	if p == nil {
		return nil
	}
	return p.bitmap
}

func (a *App) art(g *Game, wide bool) *ui.Bitmap {
	file := g.Cover
	name := "library_600x900"
	if wide {
		file = g.Banner
		name = "library_hero"
	}
	var win artworkWindow
	if a.win != nil {
		win = a.win
	}
	if file != "" {
		if im := a.requestImage(file, wide, win); im != nil {
			return im
		}
	}
	if g.ArtID == "" {
		return nil
	}
	return a.requestImage(filepath.Join(a.rt.Data, "Artwork", g.ArtID+"-"+name+".jpg"), wide, win)
}

// Budget base RGBA and encoded bytes, excluding renderer-owned levels and
// textures. Keep the last frame even if a large viewport alone exceeds budget.
func (a *App) trimImages() {
	a.stamp++
	total := 0
	for k, p := range a.images {
		if a.stamp-p.tick > imageFrames {
			delete(a.images, k)
			continue
		}
		total += p.bytes
		if p.compressed && p.releaseAt == a.stamp {
			// Release once. A raw thumbnail would only rebuild its mipmaps.
			p.bitmap.ReleasePixels()
		}
	}
	for age := uint64(imageFrames); age > 1 && total > imageBudget; age-- {
		for k, p := range a.images {
			if p.bytes > 0 && a.stamp-p.tick == age {
				delete(a.images, k)
				total -= p.bytes
				if total <= imageBudget {
					return
				}
			}
		}
	}
}
