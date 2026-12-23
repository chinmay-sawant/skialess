package bitmap_test

import (
	"context"
	"testing"

	"github.com/chinmay-sawant/skialess/bitmap"
	"github.com/chinmay-sawant/skialess/replayable"
)

// TestSoftwarePainterUprightText: glyphs of an upright vertical run stand
// upright. A turned "L" is wider than it is tall.
func TestSoftwarePainterUprightText(t *testing.T) {
	t.Parallel()

	const source = `<body style="margin:0;background:#fff"><div style="writing-mode:vertical-rl;` +
		`text-orientation:upright;font:40px/60px sans-serif;width:60px;height:80px">L</div></body>`

	d, err := testDisplayList(context.Background(), source, 60, 80)
	if err != nil {
		t.Fatal(err)
	}

	if replayable.Replayable(d) {
		t.Error("upright run is replayable, want the software painter")
	}

	img, err := bitmap.Paint(d)
	if err != nil {
		t.Fatal(err)
	}

	// An upright L is taller than it is wide; a turned one is wider than tall.
	minX, minY, maxX, maxY := 60, 80, 0, 0

	for y := range 80 {
		for x := range 60 {
			if nrgbaAt(img, x, y).R < 128 {
				minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
			}
		}
	}

	if maxX-minX >= maxY-minY {
		t.Fatalf("the glyph inks %dx%d, want an upright L, taller than wide", maxX-minX+1, maxY-minY+1)
	}
}
