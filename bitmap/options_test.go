package bitmap_test

import (
	"context"
	"errors"
	"image"
	"image/color"
	"sync/atomic"
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/skialess/bitmap"
)

func solidRectDisplay(w, h int) *layout.Display {
	const pxPerPt = 96.0 / 72.0
	return &layout.Display{
		Width:          w,
		Height:         h,
		PointsPerPixel: 1 / pxPerPt,
		PixelPerPoint:  pxPerPt,
		Ops: []layout.DisplayOp{{
			Kind:  layout.DisplayOpFillRect,
			X:     0,
			Y:     0,
			W:     float64(w/2) / pxPerPt,
			H:     float64(h/2) / pxPerPt,
			R:     1,
			Alpha: 1,
		}},
		Order: []int{0},
	}
}

func TestPaintWithOptionsTransparent(t *testing.T) {
	t.Parallel()
	d := solidRectDisplay(40, 40)

	opaque, err := bitmap.PaintWithOptions(context.Background(), d, bitmap.PaintOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := nrgbaAt(opaque, 30, 30); got != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("opaque background = %+v, want white", got)
	}

	trans, err := bitmap.PaintWithOptions(context.Background(), d, bitmap.PaintOptions{Transparent: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := nrgbaAt(trans, 30, 30); got != (color.NRGBA{}) {
		t.Fatalf("transparent background = %+v, want zero alpha", got)
	}
	if got := nrgbaAt(trans, 10, 10); got != (color.NRGBA{R: 255, A: 255}) {
		t.Fatalf("painted rect = %+v, want red", got)
	}
}

func TestPaintWithOptionsPadding(t *testing.T) {
	t.Parallel()
	const pxPerPt = 96.0 / 72.0

	// Non-fixed red rect at (0,0)-(20,20) clipped to (5,5)-(15,15),
	// plus fixed blue rect at (20,20)-(30,30).
	nonFixed := layout.DisplayOp{
		Kind:  layout.DisplayOpFillRect,
		X:     0,
		Y:     0,
		W:     20 / pxPerPt,
		H:     20 / pxPerPt,
		R:     1,
		Alpha: 1,
	}
	nonFixed.SetOverflowClip(5/pxPerPt, 5/pxPerPt, 10/pxPerPt, 10/pxPerPt)
	fixed := layout.DisplayOp{
		Kind:  layout.DisplayOpFillRect,
		X:     20 / pxPerPt,
		Y:     20 / pxPerPt,
		W:     10 / pxPerPt,
		H:     10 / pxPerPt,
		B:     1,
		Alpha: 1,
		Fixed: true,
	}
	d := &layout.Display{
		Width:          40,
		Height:         40,
		PointsPerPixel: 1 / pxPerPt,
		PixelPerPoint:  pxPerPt,
		Ops:            []layout.DisplayOp{nonFixed, fixed},
		Order:          []int{0, 1},
	}

	img, err := bitmap.PaintWithOptions(context.Background(), d, bitmap.PaintOptions{
		Transparent: true,
		Padding:     10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := img.Bounds(), image.Rect(0, 0, 60, 60); got != want {
		t.Fatalf("bounds = %v, want %v", got, want)
	}
	// Padding margin at (2,2) stays transparent.
	if got := nrgbaAt(img, 2, 2); got != (color.NRGBA{}) {
		t.Fatalf("padding margin = %+v, want transparent", got)
	}
	// Shifted non-fixed rect: clip moved from (5..15) to (15..25).
	if got := nrgbaAt(img, 12, 12); got != (color.NRGBA{}) {
		t.Fatalf("clipped area (12,12) = %+v, want transparent", got)
	}
	if got := nrgbaAt(img, 20, 20); got != (color.NRGBA{R: 255, A: 255}) {
		t.Fatalf("shifted non-fixed rect (20,20) = %+v, want red", got)
	}
	// Shifted fixed rect: moved from (20..30) to (30..40).
	if got := nrgbaAt(img, 35, 35); got != (color.NRGBA{B: 255, A: 255}) {
		t.Fatalf("shifted fixed rect (35,35) = %+v, want blue", got)
	}
	// Caller's display must not be mutated.
	if d.Width != 40 || d.Height != 40 || d.Ops[0].XformSet || d.Ops[1].XformSet {
		t.Fatal("PaintWithOptions mutated caller display")
	}

	if _, err := bitmap.PaintWithOptions(context.Background(), d, bitmap.PaintOptions{Padding: -1}); err == nil {
		t.Fatal("negative padding succeeded, want error")
	}
}

func TestPaintWithOptionsCrop(t *testing.T) {
	t.Parallel()
	d := solidRectDisplay(40, 40) // red in (0,0)-(20,20), white elsewhere

	// Valid sub-rectangle straddling red/white boundary.
	img, err := bitmap.PaintWithOptions(context.Background(), d, bitmap.PaintOptions{
		Crop: image.Rect(10, 10, 30, 30),
	})
	if err != nil {
		t.Fatal(err)
	}
	nrgba, ok := img.(*image.NRGBA)
	if !ok {
		t.Fatalf("crop returned %T, want *image.NRGBA", img)
	}
	if got, want := nrgba.Bounds(), image.Rect(0, 0, 20, 20); got != want {
		t.Fatalf("crop bounds = %v, want %v", got, want)
	}
	if got := nrgbaAt(nrgba, 5, 5); got != (color.NRGBA{R: 255, A: 255}) {
		t.Fatalf("cropped red pixel = %+v, want red", got)
	}
	if got := nrgbaAt(nrgba, 15, 15); got != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("cropped white pixel = %+v, want white", got)
	}

	// Partial overlap clips to intersection and returns zero-origin bounds.
	partial, err := bitmap.PaintWithOptions(context.Background(), d, bitmap.PaintOptions{
		Crop: image.Rect(30, 30, 60, 60),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := partial.Bounds(), image.Rect(0, 0, 10, 10); got != want {
		t.Fatalf("partial crop bounds = %v, want %v", got, want)
	}

	// Non-intersecting crop returns ErrCropNoIntersect.
	_, err = bitmap.PaintWithOptions(context.Background(), d, bitmap.PaintOptions{
		Crop: image.Rect(50, 50, 60, 60),
	})
	if !errors.Is(err, bitmap.ErrCropNoIntersect) {
		t.Fatalf("non-intersecting crop err = %v, want ErrCropNoIntersect", err)
	}
}

func TestPaintWithOptionsMaxPixels(t *testing.T) {
	t.Parallel()
	d := solidRectDisplay(20, 20) // 400 pixels

	if _, err := bitmap.PaintWithOptions(context.Background(), d, bitmap.PaintOptions{MaxPixels: 399}); err == nil {
		t.Fatal("canvas exceeding MaxPixels succeeded")
	}
	if _, err := bitmap.PaintWithOptions(context.Background(), d, bitmap.PaintOptions{MaxPixels: 400}); err != nil {
		t.Fatalf("canvas within MaxPixels failed: %v", err)
	}
	// Padding expanding 20x20 to 30x30 (900 pixels) exceeds MaxPixels=500.
	if _, err := bitmap.PaintWithOptions(context.Background(), d, bitmap.PaintOptions{
		Padding:   5,
		MaxPixels: 500,
	}); err == nil {
		t.Fatal("padded canvas exceeding MaxPixels succeeded")
	}
}

type cancelAfterNContext struct {
	context.Context
	remaining atomic.Int32
}

func (c *cancelAfterNContext) Err() error {
	if c.remaining.Add(-1) < 0 {
		return context.Canceled
	}
	return nil
}

func TestPaintWithOptionsContextCancellation(t *testing.T) {
	t.Parallel()
	d := solidRectDisplay(40, 40)

	// Already cancelled before painting starts.
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := bitmap.PaintWithOptions(canceled, d, bitmap.PaintOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-cancelled err = %v, want context.Canceled", err)
	}

	// Cancelled mid-paint inside paintOrdered/paintGroup.
	mid := &cancelAfterNContext{Context: context.Background()}
	mid.remaining.Store(2) // allow initial check + first Order check, cancel on paintGroup
	if _, err := bitmap.PaintWithOptions(mid, d, bitmap.PaintOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("mid-paint cancelled err = %v, want context.Canceled", err)
	}
}
