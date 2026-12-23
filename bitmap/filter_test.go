package bitmap_test

import (
	"image/color"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/skialess/bitmap"
)

// Each filter function changes the painted color; the expected values are
// Chrome's for the same markup.
func TestFilterFunctions(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		filter string
		x, y   int
		want   color.NRGBA
	}{
		{"brightness(0.5)", 20, 20, color.NRGBA{102, 51, 26, 255}},
		{"contrast(50%)", 20, 20, color.NRGBA{166, 115, 89, 255}},
		{"grayscale(1)", 20, 20, color.NRGBA{120, 120, 120, 255}},
		{"sepia()", 20, 20, color.NRGBA{168, 150, 117, 255}},
		{"invert(1)", 20, 20, color.NRGBA{51, 153, 204, 255}},
		{"hue-rotate(90deg)", 20, 20, color.NRGBA{51, 149, 36, 255}},
		{"saturate(0)", 20, 20, color.NRGBA{120, 120, 120, 255}},
		{"opacity(0.5)", 20, 20, color.NRGBA{230, 179, 153, 255}},
		{"drop-shadow(20px 0 rgb(0, 0, 255))", 50, 20, color.NRGBA{0, 0, 255, 255}},
		// The list runs left to right.
		{"invert(1) brightness(0.5)", 20, 20, color.NRGBA{26, 77, 102, 255}},
		{"brightness(0.5) invert(1)", 20, 20, color.NRGBA{153, 204, 230, 255}},
	} {
		display, err := testDisplayList(t.Context(), `<body style="margin:0"><div style="width:40px;`+
			`height:40px;background:#cc6633;filter:`+tc.filter+`"></div>`, 80, 60)
		if err != nil {
			t.Fatal(err)
		}

		img, err := bitmap.Paint(display)
		if err != nil {
			t.Fatal(err)
		}

		got := nrgbaAt(img, tc.x, tc.y)

		for i, pair := range [][2]uint8{{got.R, tc.want.R}, {got.G, tc.want.G}, {got.B, tc.want.B}} {
			if diff := int(pair[0]) - int(pair[1]); diff < -2 || diff > 2 {
				t.Errorf("%s at (%d,%d) channel %d: got %v, want %v", tc.filter, tc.x, tc.y, i, got, tc.want)

				break
			}
		}
	}
}

// A shadow inside a plain isolation group is not cut at the child's ops.
func TestFilterShadowSpreadsPastParentGroup(t *testing.T) {
	t.Parallel()

	display, err := testDisplayList(t.Context(), `<body style="margin:0"><div style="isolation:isolate">`+
		`<div style="width:20px;height:20px;background:#000;filter:drop-shadow(30px 0 red)"></div></div>`, 80, 40)
	if err != nil {
		t.Fatal(err)
	}

	img, err := bitmap.Paint(display)
	if err != nil {
		t.Fatal(err)
	}

	if got := nrgbaAt(img, 40, 10); got.R < 250 || got.G > 5 {
		t.Fatalf("shadow pixel %v, want red", got)
	}
}

// A gradient is an image in the display list. With HostFilters layout leaves it
// unfiltered, so the group filters it once.
func TestFilterGradientInvertedOnce(t *testing.T) {
	t.Parallel()

	doc, err := html.Parse([]byte(`<body style="margin:0"><div style="width:40px;height:40px;` +
		`background:linear-gradient(#cc6633,#cc6633);filter:invert(1)"></div>`))
	if err != nil {
		t.Fatal(err)
	}

	styled, err := css.Apply(t.Context(), doc, css.Options{WidthPx: 80, HeightPx: 60, Media: "screen"})
	if err != nil {
		t.Fatal(err)
	}

	display, err := layout.DisplayListOptions(t.Context(), styled, layout.Options{HostFilters: true})
	if err != nil {
		t.Fatal(err)
	}

	img, err := bitmap.Paint(display)
	if err != nil {
		t.Fatal(err)
	}

	if got := nrgbaAt(img, 20, 20); got.R > 53 || got.R < 49 || got.B < 202 {
		t.Fatalf("pixel %v, want the gradient inverted once (51,153,204)", got)
	}
}
