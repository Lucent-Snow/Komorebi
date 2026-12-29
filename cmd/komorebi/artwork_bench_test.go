package main

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func sampleArtwork(t testing.TB, width, height int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			i := y*img.Stride + 4*x
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = byte(x), byte(y), byte(x+y), 255
		}
	}
	var data bytes.Buffer
	if err := jpeg.Encode(&data, img, nil); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "sample.jpg")
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

// Exercise MyGo's offscreen CPU renderer with a moving, already loaded poster.
// The Metal renderer can keep a texture resident even after ReleasePixels.
func BenchmarkArtwork(b *testing.B) {
	for _, w := range []int{600, 1800} {
		h := w * 3 / 2
		g := &Game{Cover: sampleArtwork(b, w, h)}
		b.Run(fmt.Sprintf("%dx%d/Load", w, h), func(b *testing.B) {
			a := newApp(&Library{}, Runtime{})
			for b.Loop() {
				delete(a.images, g.Cover)
				if a.art(g, false) == nil {
					b.Fatal("poster decode failed")
				}
			}
			w, h := a.art(g, false).Size()
			b.ReportMetric(float64(4*w*h), "base-RGBA-B")
		})
		b.Run(fmt.Sprintf("%dx%d/Scroll", w, h), func(b *testing.B) {
			a := newApp(&Library{}, Runtime{})
			offset := float32(0)
			tt := ui.NewTester(func(c *ui.Context) {
				a.trimImages()
				ui.Image(c, a.art(g, false)).Size(192, 288).Translate(0, offset)
			}, 192, 288)
			tt.Frame()
			for b.Loop() {
				offset = -4 - offset
				tt.Frame()
			}
		})
	}
}
