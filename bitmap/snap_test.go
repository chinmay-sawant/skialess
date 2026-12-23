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

// An identity transform leaves an upright stroke on the same snapped pixels as
// an unset transform.
func TestThinLineWithIdentityTransformSnaps(t *testing.T) {
	plain := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	ident := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	opPlain := &layout.DisplayOp{Kind: layout.DisplayOpLine, X: 0, Y: 10.4 / pxPerPt, W: 12, Width: 2.25, Alpha: 1}
	opIdent := &layout.DisplayOp{Kind: layout.DisplayOpLine, X: 0, Y: 10.4 / pxPerPt, W: 12, Width: 2.25, Alpha: 1}
	opIdent.SetXform(layout.IdentityMatrix())

	if err := paintOp(plain, opPlain, newFaceCache()); err != nil {
		t.Fatal(err)
	}
	if err := paintOp(ident, opIdent, newFaceCache()); err != nil {
		t.Fatal(err)
	}

	if string(plain.Pix) != string(ident.Pix) {
		t.Fatal("identity transform changed snapped line pixels")
	}
}
