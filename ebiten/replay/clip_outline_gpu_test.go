package replay

import (
	"context"
	"image"
	"os"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// TestGPUClipAndHollowOutline: a box painted past its overflow ancestor is
// clipped, and text with a transparent fill shows only its outline.
func TestGPUClipAndHollowOutline(t *testing.T) {
	if os.Getenv("OWNFRAME_REPLAY_GPU_TEST") != "1" {
		t.Skip("requires an isolated graphics session")
	}

	const page = `<body style="margin:0;background:#fff">` +
		`<div style="width:40px;height:40px;overflow:hidden"><div style="width:100px;height:100px;background:#f00"></div></div>` +
		`<div style="font:bold 90px sans-serif;color:transparent;-webkit-text-stroke:2px #000">I</div></body>`

	check := func() {
		d, err := testDisplayList(context.Background(), page, 200, 200)
		if err != nil {
			t.Fatal(err)
		}

		img := newParityImage(200, 200)
		defer img.Deallocate()

		img.Fill(image.White)
		DrawZoomed(img, d, 1, 0, 0, 0, 0, 0)

		pixels := make([]byte, 200*200*4)
		img.ReadPixels(pixels)

		at := func(x, y int) (byte, byte) { return pixels[(y*200+x)*4], pixels[(y*200+x)*4+1] }

		if _, g := at(20, 20); g != 0 {
			t.Errorf("inside the clip: green %d, want red fill", g)
		}

		if _, g := at(70, 20); g != 255 {
			t.Errorf("outside the clip: green %d, want white", g)
		}

		// Across the stem of the I: dark edges with white between them.
		runs, dark := 0, false
		for x := range 100 {
			r, _ := at(x, 90)
			if r < 100 && !dark {
				runs++
			}

			dark = r < 100
		}

		if runs != 2 {
			t.Errorf("outline crossings on the stem = %d, want 2 edges of a hollow glyph", runs)
		}
	}

	if err := ebiten.RunGame(&zoomGame{check: check}); err != nil {
		t.Fatal(err)
	}
}
