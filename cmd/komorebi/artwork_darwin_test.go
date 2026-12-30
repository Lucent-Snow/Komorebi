//go:build darwin && !ios && cgo

package main

import (
	"bytes"
	"image"
	"os"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestArtworkImageIO(t *testing.T) {
	data, err := os.ReadFile(sampleArtwork(t, 96, 64))
	if err != nil {
		t.Fatal(err)
	}
	// EXIF orientation 6 rotates the gradient clockwise.
	exif := []byte{0xff, 0xe1, 0, 34, 'E', 'x', 'i', 'f', 0, 0, 'M', 'M', 0, 42,
		0, 0, 0, 8, 0, 1, 1, 18, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0, 0, 0, 0, 0}
	data = slices.Insert(data, 2, exif...)
	s, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	b := jpegThumbnail(data, s, 48)
	if b == nil {
		t.Fatal("ImageIO failed")
	}
	if w, h := b.Size(); w != 32 || h != 48 {
		t.Fatalf("rotated dimensions %dx%d", w, h)
	}
	img := ui.Render(func(c *ui.Context) { ui.Image(c, b).Size(32, 48) }, 32, 48, 1)
	top, bottom := img.RGBAAt(2, 2), img.RGBAAt(29, 45)
	if top.R > 12 || top.G < 45 || top.B < 45 || top.A != 255 ||
		bottom.R < 80 || bottom.G > 12 || bottom.B < 80 || bottom.A != 255 {
		t.Fatalf("rotated colors %v %v", top, bottom)
	}
	if jpegThumbnail(data[:len(data)-2], s, 48) != nil {
		t.Fatal("incomplete JPEG should go through normal validation")
	}
}
