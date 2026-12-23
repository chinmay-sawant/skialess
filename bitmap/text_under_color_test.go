package bitmap_test

import (
	"context"
	"image/color"
	"testing"

	"github.com/chinmay-sawant/skialess/bitmap"
)

// TestSoftwarePainterGradientTextUnderColor: the run color, at its own alpha,
// shows where a gradient text fill is transparent. A transparent color leaves
// the page there.
func TestSoftwarePainterGradientTextUnderColor(t *testing.T) {
	t.Parallel()

	cases := map[string]color.NRGBA{
		"#f00":             {R: 255, A: 255},
		"rgba(255,0,0,.5)": {R: 255, G: 127, B: 127, A: 255},
		"transparent":      {R: 255, G: 255, B: 255, A: 255},
	}

	for css, want := range cases {
		source := `<body style="margin:0;background:#fff"><div style="width:200px;font:bold 60px sans-serif;` +
			`line-height:70px;color:` + css + `;background-image:linear-gradient(90deg,transparent 0 50%,#00f 50% 100%);` +
			`background-clip:text">&#9608;&#9608;&#9608;&#9608;&#9608;</div></body>`

		d, err := testDisplayList(context.Background(), source, 200, 70)
		if err != nil {
			t.Fatal(err)
		}

		img, err := bitmap.Paint(d)
		if err != nil {
			t.Fatal(err)
		}

		got := nrgbaAt(img, 50, 35)
		if absDiff(got.R, want.R) > 2 || absDiff(got.G, want.G) > 2 || absDiff(got.B, want.B) > 2 {
			t.Errorf("color %s: transparent stop paints %v, want %v", css, got, want)
		}
	}
}

func absDiff(a, b uint8) int {
	return max(int(a)-int(b), int(b)-int(a))
}
