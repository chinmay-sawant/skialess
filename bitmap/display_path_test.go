package bitmap_test

import (
	"context"
	"image/color"
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"

	"github.com/chinmay-sawant/skialess/bitmap"
)

// perspectivePage turns a solid card 50 degrees about the y axis under a
// perspective camera. The near side is taller than the far side, so the card
// is a trapezoid, not a rectangle.
const perspectivePage = `<body style="margin:0;background:#ffffff">` +
	`<div style="perspective:200px;width:300px;height:120px">` +
	`<div style="width:120px;height:80px;margin:20px auto;background:#3060c0;transform:rotateY(50deg)"></div>` +
	`</div></body>`

// TestBitmapPaintsPerspectiveFillAsPolygon checks that a rect moved through a
// perspective projection paints its polygon, not the bounding box of it.
func TestBitmapPaintsPerspectiveFillAsPolygon(t *testing.T) {
	t.Parallel()

	display, err := testDisplayList(context.Background(), perspectivePage, 300, 120)
	if err != nil {
		t.Fatal(err)
	}

	var card *layout.DisplayOp

	for index := range display.Ops {
		op := &display.Ops[index]
		if _, ok := op.PathValue(); ok && op.Kind == layout.DisplayOpFillRect {
			card = op
		}
	}

	if card == nil {
		t.Fatal("no projected fill rect carries a display path")
	}

	img, err := bitmap.Paint(display)
	if err != nil {
		t.Fatalf("bitmap paint: %v", err)
	}

	const ptToPx = 96.0 / 72.0

	left := int((card.X + 1) * ptToPx)
	right := int((card.X + card.W - 1) * ptToPx)
	top := int((card.Y + 1) * ptToPx)
	mid := int((card.Y + card.H/2) * ptToPx)
	fill := color.NRGBA{R: 0x30, G: 0x60, B: 0xc0, A: 0xff}

	if got := bitmapPixel(t, img, left, mid); got != fill {
		t.Fatalf("card centre-left = %+v, want the fill %+v", got, fill)
	}

	nearTop := bitmapPixel(t, img, left, top) == fill
	farTop := bitmapPixel(t, img, right, top) == fill

	if nearTop == farTop {
		t.Fatalf("top corners of the bounding box: near filled=%v far filled=%v, want exactly one (a trapezoid)", nearTop, farTop)
	}
}
