package bitmap_test

import (
	"context"
	"image/color"
	"testing"

	"github.com/chinmay-sawant/skialess/bitmap"
)

// TestSoftwarePainterGradientStrokeUnderColor: the stroke color, at its own
// alpha, shows where a stroke-image gradient is transparent, and does not fade
// the gradient where it is opaque.
func TestSoftwarePainterGradientStrokeUnderColor(t *testing.T) {
	t.Parallel()

	cases := map[string]color.NRGBA{
		"#f00":             {R: 255, A: 255},
		"rgba(255,0,0,.5)": {R: 255, G: 127, B: 127, A: 255},
		"transparent":      {R: 255, G: 255, B: 255, A: 255},
	}

	for css, want := range cases {
		source := `<body style="margin:0;background:#fff"><div style="width:200px;font:bold 60px sans-serif;` +
			`line-height:70px;padding-left:20px;color:#0f0;-webkit-text-stroke:16px ` + css +
			`;stroke-image:linear-gradient(90deg,transparent 0 50%,#00f 50% 100%)">&#9612;&#9612;&#9612;&#9612;</div></body>`

		d, err := testDisplayList(context.Background(), source, 240, 70)
		if err != nil {
			t.Fatal(err)
		}

		img, err := bitmap.Paint(d)
		if err != nil {
			t.Fatal(err)
		}

		// x=15 lies in the outline left of the first block glyph.
		left := nrgbaAt(img, 15, 35)
		blue := false

		for y := range img.Bounds().Dy() {
			for x := 110; x < img.Bounds().Dx(); x++ {
				blue = blue || nrgbaAt(img, x, y) == (color.NRGBA{B: 255, A: 255})
			}
		}

		if absDiff(left.R, want.R) > 2 || absDiff(left.G, want.G) > 2 || absDiff(left.B, want.B) > 2 {
			t.Errorf("stroke %s: transparent stop paints %v, want %v", css, left, want)
		}

		if !blue {
			t.Errorf("stroke %s: the opaque stop paints no solid blue outline", css)
		}
	}
}
