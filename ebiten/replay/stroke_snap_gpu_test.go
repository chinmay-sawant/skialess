package replay

import (
	"image"
	"os"
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/hajimehoshi/ebiten/v2"
)

// A 1px rounded border on a whole-pixel box must land on one solid row, so
// its straight edges meet the corner arcs without spurs.
func TestGPURoundedStrokeSnapsToPixels(t *testing.T) {
	if os.Getenv("OWNFRAME_REPLAY_GPU_TEST") != "1" {
		t.Skip("requires an isolated graphics session")
	}

	check := func() {
		img := newParityImage(60, 40)
		defer img.Deallocate()

		img.Fill(image.Black)

		op := layout.DisplayOp{
			Kind: layout.DisplayOpStrokeRect,
			X:    10 / pxPerPt, Y: 10 / pxPerPt, W: 40 / pxPerPt, H: 20 / pxPerPt,
			Width: 1 / pxPerPt, Radius: 6 / pxPerPt, RadiusY: 6 / pxPerPt,
			R: 1, G: 1, B: 1,
		}
		(&Renderer{}).drawStrokeRect(img, &op, 0, 0)

		pixels := make([]byte, 60*40*4)
		img.ReadPixels(pixels)
		at := func(x, y int) byte { return pixels[(y*60+x)*4] }

		// The border covers columns 10..50 and rows 10..30, one pixel wide.
		for x := 16; x <= 44; x++ {
			for _, row := range [][2]int{{10, 9}, {30, 31}} {
				if at(x, row[0]) != 255 || at(x, row[1]) != 0 {
					t.Errorf("x=%d: edge row %d = %d, outside = %d", x, row[0], at(x, row[0]), at(x, row[1]))
				}
			}
		}

		for y := 16; y <= 24; y++ {
			for _, col := range [][2]int{{10, 9}, {50, 51}} {
				if at(col[0], y) != 255 || at(col[1], y) != 0 {
					t.Errorf("y=%d: edge column %d = %d, outside = %d", y, col[0], at(col[0], y), at(col[1], y))
				}
			}
		}
	}

	if err := ebiten.RunGame(&zoomGame{check: check}); err != nil {
		t.Fatal(err)
	}
}
