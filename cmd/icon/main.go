// Build the original vector mark on a macOS icon plate.
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
)

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("icon output directory required")
	}
	dir := os.Args[1]
	must(os.MkdirAll(dir, 0755))
	data, err := os.ReadFile("assets/mark.svg")
	must(err)
	logo := ui.MustParseSVG(data)
	const side = 1024
	canvas := image.NewRGBA(image.Rect(0, 0, side, side))
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			rx := math.Abs(float64(x)-511.5) / 413
			ry := math.Abs(float64(y)-505.5) / 413
			d := math.Pow(math.Pow(rx, 4.7)+math.Pow(ry, 4.7), 1/4.7)
			sy := math.Abs(float64(y)-520.5) / 413
			shadow := math.Pow(math.Pow(rx, 4.7)+math.Pow(sy, 4.7), 1/4.7)
			switch {
			case d < 1:
				t := float64(y) / side
				v := math.Max(0, 1-math.Abs(d-.996)*165)
				canvas.SetRGBA(x, y, color.RGBA{R: uint8(min(255, 255-29*t*t+v*15)), G: uint8(min(255, 255-15*t*t+v*15)), B: 255, A: 255})
			case shadow < 1.17:
				alpha := uint8(52 * math.Exp(-math.Pow(max(0, shadow-1)*21, 2)))
				canvas.SetRGBA(x, y, color.RGBA{R: alpha / 5, G: alpha / 3, B: alpha / 2, A: alpha})
			}
		}
	}
	mark := logo.Image(754, 754, color.White)
	draw.Draw(canvas, image.Rect(135, 128, 889, 882), mark, image.Point{}, draw.Over)
	for _, n := range []int{16, 32, 128, 256, 512} {
		for i := 1; i <= 2; i++ {
			suffix := ""
			if i == 2 {
				suffix = "@2x"
			}
			dst := image.NewRGBA(image.Rect(0, 0, n*i, n*i))
			draw.CatmullRom.Scale(dst, dst.Bounds(), canvas, canvas.Bounds(), draw.Src, nil)
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("icon_%dx%d%s.png", n, n, suffix)))
			must(err)
			must(png.Encode(f, dst))
			must(f.Close())
		}
	}
}
