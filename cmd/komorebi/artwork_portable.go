//go:build !darwin || ios || !cgo

package main

import (
	"image"

	"github.com/egoist/mygo/ui"
)

func jpegThumbnail([]byte, image.Config, int) *ui.Bitmap { return nil }
