// Package bitmap paints display operations into a software image for fallback
// pages and PNG export. It consumes layout geometry without applying CSS.
package bitmap

import (
	"context"
	"errors"
	"fmt"
	"image"

	"github.com/chinmay-sawant/blinkless/layout"
)

const cssDPI = 96.0
const pointsPerInch = 72.0
const pxPerPt = cssDPI / pointsPerInch

// ErrCropNoIntersect is returned by PaintWithOptions when a non-empty Crop
// rectangle does not intersect the painted canvas bounds.
var ErrCropNoIntersect = errors.New("bitmap: crop rectangle does not intersect canvas")

// PaintOptions configures software rasterization in PaintWithOptions.
type PaintOptions struct {
	Transparent bool
	Padding     int
	Crop        image.Rectangle
	MaxPixels   int // <= 0 defaults to 16_777_216
}

// Paint returns the software painting. A nil or empty display paints
// nothing and reports no error; unsupported content is an error the caller
// handles, so no silent picture ever leaves here.
func Paint(d *layout.Display) (image.Image, error) {
	return PaintWithOptions(context.Background(), d, PaintOptions{})
}

// PaintWithOptions paints d with the given rasterization options and honors
// context cancellation.
func PaintWithOptions(ctx context.Context, d *layout.Display, opts PaintOptions) (image.Image, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if opts.Padding < 0 {
		return nil, fmt.Errorf("bitmap: negative padding %d", opts.Padding)
	}
	if d == nil || d.Width < 1 || d.Height < 1 {
		return nil, nil
	}
	// Upright vertical runs become one horizontal op per glyph; drawn as they
	// stand, the glyphs would turn with the column.
	d = d.ExpandUprightText()
	maxPx := opts.MaxPixels
	if maxPx <= 0 {
		maxPx = maxPixels
	}
	if opts.Padding > 0 {
		if opts.Padding > maxPx/2 || d.Width > maxPx-2*opts.Padding || d.Height > maxPx-2*opts.Padding {
			return nil, fmt.Errorf("bitmap: canvas exceeds %d pixels", maxPx)
		}
		pad := float64(opts.Padding)
		d = translateDisplay(d, d.Width+2*opts.Padding, d.Height+2*opts.Padding, pad, pad, 1, true)
	}
	canvas := image.Rect(0, 0, d.Width, d.Height)
	var crop image.Rectangle
	if !opts.Crop.Empty() {
		crop = opts.Crop.Intersect(canvas)
		if crop.Empty() {
			return nil, ErrCropNoIntersect
		}
		if !crop.Eq(canvas) {
			d = translateDisplay(d, crop.Dx(), crop.Dy(), -float64(crop.Min.X), -float64(crop.Min.Y), 1, true)
			canvas = image.Rect(0, 0, d.Width, d.Height)
			crop = image.Rectangle{}
		}
	}
	if err := validate(d, maxPx); err != nil {
		return nil, err
	}
	img := image.NewNRGBA(canvas)
	if !opts.Transparent {
		clearWhite(img)
	}
	faces := newFaceCache()
	defer faces.close()
	if err := paintOrdered(ctx, img, d, faces); err != nil {
		return nil, err
	}
	if !crop.Empty() && !crop.Eq(canvas) {
		return cropNRGBA(img, crop), nil
	}
	return img, nil
}

func cropNRGBA(src *image.NRGBA, r image.Rectangle) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	rowBytes := r.Dx() * 4
	for y := range r.Dy() {
		srcOff := src.PixOffset(r.Min.X, r.Min.Y+y)
		dstOff := dst.PixOffset(0, y)
		copy(dst.Pix[dstOff:dstOff+rowBytes], src.Pix[srcOff:srcOff+rowBytes])
	}
	return dst
}
