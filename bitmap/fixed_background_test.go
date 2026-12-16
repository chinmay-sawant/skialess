package bitmap_test

import (
	"context"
	"image/color"
	"testing"

	"github.com/chinmay-sawant/skialess/bitmap"
)

// TestFixedBackgroundTemplateCropsSource proves the single-canvas rasterizer
// crops a fixed background template to its clipped element rect instead of
// squeezing the whole page-anchored tile into the box. The 80px box sits at
// x 120..200 on a 200px page, so it shows only the blue half of the fixed
// 50% red / 50% blue horizontal gradient.
func TestFixedBackgroundTemplateCropsSource(t *testing.T) {
	const source = `<body style="margin:0">` +
		`<div style="width:80px;height:40px;margin-left:120px;margin-top:10px;` +
		`background-image:linear-gradient(90deg,#ff0000 50%,#0000ff 50%);` +
		`background-repeat:no-repeat;background-attachment:fixed"></div></body>`

	d, err := testDisplayListWithImages(context.Background(), source, 200, 150, nil)
	if err != nil {
		t.Fatal(err)
	}

	img, err := bitmap.Paint(d)
	if err != nil {
		t.Fatal(err)
	}

	got, ok := color.NRGBAModel.Convert(img.At(125, 15)).(color.NRGBA)
	if !ok {
		t.Fatal("pixel model changed")
	}

	if got.R > 80 || got.B < 180 {
		t.Fatalf("fixed background pixel at (125,15) = %+v, want blue from the page-anchored right half", got)
	}
}
