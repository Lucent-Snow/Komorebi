package main

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"

	"github.com/Lucent-Snow/Komorebi/assets"
	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp"
)

var markArt = ui.MustParseSVG(assets.Mark)
var skyArt = ui.MustParseSVG(assets.Sky)
var nightArt = ui.MustParseSVG(assets.Night)

type photo struct {
	bitmap *ui.Bitmap
	tick   uint64
}

func (a *App) bitmap(path string) *ui.Bitmap {
	if path == "" {
		return nil
	}
	if p, ok := a.images[path]; ok {
		p.tick = a.stamp
		return p.bitmap
	}
	var b *ui.Bitmap
	if f, err := os.Stat(path); err == nil && f.Mode().IsRegular() && f.Size() < 24<<20 {
		if data, err := os.ReadFile(path); err == nil {
			if s, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && s.Width > 0 && s.Height > 0 && int64(s.Width)*int64(s.Height) <= 16e6 {
				b, _ = ui.DecodeBitmap(data)
			}
		}
	}
	a.images[path] = &photo{b, a.stamp}
	return b
}

func (a *App) art(g *Game, wide bool) *ui.Bitmap {
	file := g.Cover
	name := "library_600x900"
	if wide {
		file = g.Banner
		name = "library_hero"
	}
	if file != "" {
		if im := a.bitmap(file); im != nil {
			return im
		}
	}
	if g.ArtID == "" {
		return nil
	}
	return a.bitmap(filepath.Join(a.rt.Data, "Artwork", g.ArtID+"-"+name+".jpg"))
}

// Retain the compressed image while its poster is near the viewport. Using
// frames keeps a large shelf from evicting its own first row on every pass.
func (a *App) trimImages() {
	a.stamp++
	for k, p := range a.images {
		if a.stamp-p.tick > 4 {
			delete(a.images, k)
			continue
		}
		if p.bitmap != nil {
			p.bitmap.ReleasePixels()
		}
	}
}
