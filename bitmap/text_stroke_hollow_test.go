package bitmap_test

import (
	"context"
	"testing"

	"github.com/chinmay-sawant/skialess/bitmap"
)

// clearFill is the alpha blinkless gives a transparent text color. It is set on
// the op here because the pinned engine release predates it.
const clearFill = 1.0 / 512

// inkPixels counts the dark and the red pixels of one "I" drawn with the style.
func inkPixels(t *testing.T, style string, alpha float64) (int, int) {
	t.Helper()

	d, err := testDisplayList(context.Background(), `<body style="margin:0;background:#fff">`+
		`<div style="font:100px sans-serif;margin:20px;`+style+`">I</div></body>`, 160, 160)
	if err != nil {
		t.Fatal(err)
	}

	for i := range d.Ops {
		if d.Ops[i].Text != "" {
			d.Ops[i].Alpha = alpha
		}
	}

	img, err := bitmap.Paint(d)
	if err != nil {
		t.Fatal(err)
	}

	dark, red := 0, 0
	bounds := img.Bounds()

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			c := nrgbaAt(img, x, y)

			switch {
			case c.R < 128 && c.G < 128 && c.B < 128:
				dark++
			case c.R > 128 && c.G < 128:
				red++
			}
		}
	}

	return dark, red
}

// Transparent fill leaves only the outline, as in Chrome. An opaque fill still
// covers the inner half of the stroke.
func TestTextStrokeIsHollowUnderTransparentFill(t *testing.T) {
	t.Parallel()

	const stroked = "color:#f00;-webkit-text-stroke:2px #000"

	solid, _ := inkPixels(t, "color:#000", 0)

	if outline, red := inkPixels(t, stroked, clearFill); outline == 0 || outline >= solid*3/4 || red != 0 {
		t.Errorf("transparent fill: %d dark, %d red pixels, want only an outline of the %d pixel glyph",
			outline, red, solid)
	}

	if _, red := inkPixels(t, stroked, 0); red == 0 {
		t.Error("opaque fill lost under the stroke")
	}
}
