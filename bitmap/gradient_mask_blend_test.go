package bitmap_test

import (
	"context"
	"image/color"
	"testing"

	"github.com/chinmay-sawant/skialess/bitmap"
)

func paintPage(t *testing.T, page string, w, h int) func(x, y int) color.NRGBA {
	t.Helper()

	display, err := testDisplayList(context.Background(), page, w, h)
	if err != nil {
		t.Fatal(err)
	}

	img, err := bitmap.Paint(display)
	if err != nil {
		t.Fatalf("bitmap paint: %v", err)
	}

	return func(x, y int) color.NRGBA { return bitmapPixel(t, img, x, y) }
}

// A gradient mask is sized to the box, so it fades out once and does not
// repeat a second tile at the far edge.
func TestBitmapGradientMaskFillsBoxOnce(t *testing.T) {
	t.Parallel()

	px := paintPage(t, `<body style="margin:0;background:#fff"><div style="width:200px;height:30px;background:#000;`+
		`-webkit-mask-image:linear-gradient(90deg,#000 60%,transparent 100%)"></div></body>`, 220, 40)

	if got := px(10, 15); got.R > 20 {
		t.Errorf("left of the box = %+v, want opaque black", got)
	}

	if got := px(196, 15); got.R < 200 {
		t.Errorf("right edge = %+v, want faded to the white page (no second tile)", got)
	}
}

// background-blend-mode:multiply darkens the circle over the colored
// background instead of painting it with its own color.
func TestBitmapBackgroundBlendModeMultiply(t *testing.T) {
	t.Parallel()

	page := func(mode string) func(x, y int) color.NRGBA {
		return paintPage(t, `<body style="margin:0;background:#fff"><div style="width:200px;height:40px;background-color:#f2b705;`+
			`background-image:radial-gradient(circle at 50% 50%,#1f4b99 14px,transparent 15px);background-repeat:no-repeat;`+
			`background-blend-mode:`+mode+`"></div></body>`, 220, 50)
	}

	// (100, 20) is the circle centre: the div is 200x40 and the gradient
	// sits at 50% 50% with a 14px stop, so (133, 27) would miss it.
	normal, multiply := page("normal")(100, 20), page("multiply")(100, 20)

	if normal == multiply {
		t.Fatalf("multiply left the circle at %+v, same as normal", multiply)
	}

	if multiply.B > 40 || multiply.R > 60 {
		t.Errorf("multiply of blue over yellow = %+v, want a dark green", multiply)
	}
}
