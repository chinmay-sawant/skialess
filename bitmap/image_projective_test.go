package bitmap_test

import (
	"context"
	"testing"

	"github.com/chinmay-sawant/skialess/bitmap"
	"github.com/chinmay-sawant/skialess/replayable"
)

// A gradient rotated about the y axis under perspective draws as a trapezoid:
// the near side is taller than the box and the far side shorter.
func TestProjectedImageIsATrapezoid(t *testing.T) {
	t.Parallel()

	const source = `<body style="margin:0;background:#fff"><div style="perspective:200px;width:200px;height:200px">` +
		`<div style="position:absolute;left:50px;top:70px;width:100px;height:60px;` +
		`background:linear-gradient(#f00,#f00);transform:rotateY(50deg)"></div></div></body>`

	d, err := testDisplayList(context.Background(), source, 200, 200)
	if err != nil {
		t.Fatal(err)
	}

	if replayable.Replayable(d) {
		t.Error("projected image is replayable, want the software painter")
	}

	img, err := bitmap.Paint(d)
	if err != nil {
		t.Fatal(err)
	}

	left, right, first, last := 0, 0, -1, -1

	for x := range 200 {
		n := 0

		for y := range 200 {
			if c := nrgbaAt(img, x, y); c.R > 200 && c.G < 60 {
				n++
			}
		}

		if n == 0 {
			continue
		}

		if first < 0 {
			first = x
		}

		last = x
	}

	for y := range 200 {
		if c := nrgbaAt(img, first+2, y); c.R > 200 && c.G < 60 {
			left++
		}

		if c := nrgbaAt(img, last-2, y); c.R > 200 && c.G < 60 {
			right++
		}
	}

	if first < 0 || min(left, right) == 0 || max(left, right)-min(left, right) < 15 {
		t.Fatalf("columns %d..%d are %d and %d tall, want a trapezoid", first, last, left, right)
	}
}
