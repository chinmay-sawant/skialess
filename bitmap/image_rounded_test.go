package bitmap

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

func TestPaintRoundedImageClipsCorners(t *testing.T) {
	t.Parallel()

	src := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	for y := range 40 {
		for x := range 40 {
			src.SetNRGBA(x, y, color.NRGBA{R: 20, G: 200, B: 80, A: 255})
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}

	rawPNG := buf.Bytes()
	doc, err := html.Parse([]byte(`<body style="margin:0;background:#fff"><div style="width:120px;height:40px;border-radius:16px;background-image:url(cover);background-size:40px 40px;background-repeat:no-repeat"></div></body>`))
	if err != nil {
		t.Fatal(err)
	}

	styled, err := css.Apply(t.Context(), doc, css.Options{WidthPx: 120, HeightPx: 40, Media: "screen"})
	if err != nil {
		t.Fatal(err)
	}

	disp, err := layout.DisplayListOptions(t.Context(), styled, layout.Options{
		Images:                 func(string) ([]byte, error) { return rawPNG, nil },
		HostRoundedBackgrounds: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	img, err := Paint(disp)
	if err != nil {
		t.Fatal(err)
	}

	// Top-left corner (0,0) is rounded -> stays white; top-right of the 40x40 image (39,0) is inside the 120px box -> stays green.
	tl := color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA)
	if tl.R != 255 || tl.G != 255 || tl.B != 255 {
		t.Fatalf("top-left corner not clipped: got %+v, want white", tl)
	}
	tr := color.NRGBAModel.Convert(img.At(39, 0)).(color.NRGBA)
	if tr.G < 180 || tr.R > 40 {
		t.Fatalf("top-right of left-flush image unexpectedly clipped: got %+v, want green", tr)
	}
}
