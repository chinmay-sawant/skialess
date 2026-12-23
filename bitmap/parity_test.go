package bitmap_test

import (
	"context"
	"image"
	"testing"

	"github.com/chinmay-sawant/skialess/bitmap"
)

func renderParity(t *testing.T, source string) *image.NRGBA {
	t.Helper()

	display, err := testDisplayList(context.Background(), source, 200, 100)
	if err != nil {
		t.Fatal(err)
	}

	img, err := bitmap.Paint(display)
	if err != nil {
		t.Fatal(err)
	}

	out, ok := img.(*image.NRGBA)
	if !ok {
		t.Fatalf("image is %T", img)
	}

	return out
}

func countPixels(img *image.NRGBA, match func(r, g, b uint8) bool) int {
	n := 0

	for i := 0; i < len(img.Pix); i += 4 {
		if match(img.Pix[i], img.Pix[i+1], img.Pix[i+2]) {
			n++
		}
	}

	return n
}

// An outline paints over the fill, so a wide one hides part of it.
func TestTextStrokePaintsOverFill(t *testing.T) {
	const page = `<body style="margin:0;font:80px sans-serif;color:#f00">`
	red := func(r, g, b uint8) bool { return r > 200 && g < 60 && b < 60 }

	plain := countPixels(renderParity(t, page+`<div>HII</div>`), red)
	stroked := countPixels(renderParity(t, page+`<div style="-webkit-text-stroke:4px #00f">HII</div>`), red)

	if stroked >= plain*3/4 {
		t.Fatalf("red pixels %d plain, %d stroked: outline did not paint over the fill", plain, stroked)
	}
}

func TestFillBlendModeAndFilter(t *testing.T) {
	const page = `<body style="margin:0"><div style="width:100px;height:50px;background:#ff0">` +
		`<div style="width:100px;height:50px;background:#0ff;`
	green := func(r, g, b uint8) bool { return r < 40 && g > 220 && b < 40 }

	if n := countPixels(renderParity(t, page+`mix-blend-mode:multiply"></div></div>`), green); n == 0 {
		t.Fatal("multiply fill did not blend")
	}

	sharp := renderParity(t, `<body style="margin:0"><div style="margin:20px;width:40px;height:40px;background:#000"></div>`)
	soft := renderParity(t, `<body style="margin:0"><div style="margin:20px;width:40px;height:40px;`+
		`background:#000;filter:blur(4px)"></div>`)
	grey := func(r, _, _ uint8) bool { return r > 40 && r < 215 }

	if countPixels(soft, grey) <= countPixels(sharp, grey) {
		t.Fatal("filter: blur did not soften the edge")
	}
}

func TestMaskedRoundedStrokeKeepsCorners(t *testing.T) {
	img := renderParity(t, `<body style="margin:0"><div style="width:60px;height:60px;border-radius:20px;`+
		`border-top:8px solid #000;border-left:8px solid transparent"></div>`)
	if countPixels(img, func(r, _, _ uint8) bool { return r < 100 }) == 0 {
		t.Fatal("no border painted")
	}
}
