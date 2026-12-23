package bitmap

import (
	"image"
	"image/color"
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

// A 1px border line between pixel rows is one full-strength row, not two
// half-strength ones.
func TestThinLinePaintsOnWholePixels(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	op := &layout.DisplayOp{Kind: layout.DisplayOpLine, X: 0, Y: 10.4 / pxPerPt, W: 12, Width: 1 / pxPerPt, Alpha: 1}

	if err := paintOp(img, op, newFaceCache()); err != nil {
		t.Fatal(err)
	}

	black := color.NRGBA{A: channelMax}
	if got := img.NRGBAAt(5, 10); got != black {
		t.Fatalf("row 10 = %v, want solid black", got)
	}

	for _, y := range []int{9, 11} {
		if got := img.NRGBAAt(5, y); got.A != 0 {
			t.Fatalf("row %d = %v, want untouched", y, got)
		}
	}
}
