//go:build darwin && !ios && cgo

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework CoreGraphics -framework ImageIO
#import <Foundation/Foundation.h>
#import <ImageIO/ImageIO.h>

// Write the oriented thumbnail directly into the caller's RGBA buffer.
static int drawJPEG(const unsigned char *data, size_t n, int side, int small, unsigned char *pixels) {
	@autoreleasepool {
		NSData *bytes = [NSData dataWithBytes:data length:n];
		CGImageSourceRef src = CGImageSourceCreateWithData((CFDataRef)bytes,
			(CFDictionaryRef)@{(id)kCGImageSourceShouldCache: @NO});
		if (!src) return 0;
		CGImageRef img = CGImageSourceCreateThumbnailAtIndex(src, 0, (CFDictionaryRef)@{
			(id)kCGImageSourceCreateThumbnailFromImageAlways: @YES,
			(id)kCGImageSourceCreateThumbnailWithTransform: @YES,
			(id)kCGImageSourceShouldCacheImmediately: @YES,
			(id)kCGImageSourceThumbnailMaxPixelSize: @(side)
		});
		bool ok = img && CGImageSourceGetStatusAtIndex(src, 0) == kCGImageStatusComplete;
		CFRelease(src);
		if (!img) return 0;
		bool portrait = CGImageGetHeight(img) > CGImageGetWidth(img);
		int w = portrait ? small : side, h = portrait ? side : small;
		CGColorSpaceRef rgb = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
		CGContextRef ctx = CGBitmapContextCreate(pixels, w, h, 8, 4*w, rgb,
			kCGBitmapByteOrder32Big | kCGImageAlphaPremultipliedLast);
		ok = ok && ctx != NULL;
		if (ok) CGContextDrawImage(ctx, CGRectMake(0, 0, w, h), img);
		if (ctx) CGContextRelease(ctx);
		CGColorSpaceRelease(rgb);
		CGImageRelease(img);
		return ok ? w : 0;
	}
}
*/
import "C"

import (
	"bytes"
	"image"
	"image/color"

	"github.com/egoist/mygo/ui"
)

func jpegThumbnail(data []byte, s image.Config, side int) *ui.Bitmap {
	// Leave unusual color models and incomplete JPEGs to the existing decoder.
	if s.ColorModel != color.YCbCrModel || !bytes.HasSuffix(data, []byte{0xff, 0xd9}) {
		return nil
	}
	small := max(1, min(s.Width, s.Height)*side/max(s.Width, s.Height))
	pixels := make([]byte, 4*side*small)
	w := int(C.drawJPEG((*C.uchar)(&data[0]), C.size_t(len(data)), C.int(side), C.int(small), (*C.uchar)(&pixels[0])))
	if w == 0 {
		return nil
	}
	return ui.NewBitmap(&image.RGBA{Pix: pixels, Stride: 4 * w, Rect: image.Rect(0, 0, w, len(pixels)/(4*w))})
}
