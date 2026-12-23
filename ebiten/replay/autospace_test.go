package replay

import (
	"context"
	"image"
	"os"
	"testing"

	"github.com/chinmay-sawant/skialess/bitmap"
	"github.com/hajimehoshi/ebiten/v2"
)

const autospacePage = `<body style="margin:0;background:#fff">` +
	`<div style="font:48px sans-serif;text-autospace:normal">国A国B国</div></body>`

// TestGPUAutospaceBetweenRuns: layout splits ideographs and Latin into one op
// per font and leaves the gap between them for the painter, so each glyph must
// start where the bitmap painter puts it.
func TestGPUAutospaceBetweenRuns(t *testing.T) {
	if os.Getenv("OWNFRAME_REPLAY_GPU_TEST") != "1" {
		t.Skip("requires an isolated graphics session")
	}

	check := func() {
		d, err := testDisplayList(context.Background(), autospacePage, 320, 80)
		if err != nil {
			t.Fatal(err)
		}

		renderer := &Renderer{}
		renderer.prepareAutospace(d)

		if len(renderer.autospace) == 0 {
			t.Skip("no font split on this host, so no gap between ops")
		}

		cpu, err := bitmap.Paint(d)
		if err != nil {
			t.Fatal(err)
		}

		img := newParityImage(320, 80)
		defer img.Deallocate()

		img.Fill(image.White)
		DrawZoomed(img, d, 1, 0, 0, 0, 0, 0)

		pixels := make([]byte, 320*80*4)
		img.ReadPixels(pixels)

		// The first and last inked column of every glyph must match.
		edges := func(dark func(x, y int) bool) []int {
			var out []int

			inked := false

			for x := range 320 {
				column := false
				for y := range 80 {
					column = column || dark(x, y)
				}

				if column != inked {
					out = append(out, x)
					inked = column
				}
			}

			return out
		}
		got := edges(func(x, y int) bool { return pixels[(y*320+x)*4] < 128 })
		want := edges(func(x, y int) bool {
			r, _, _, _ := cpu.At(x, y).RGBA()

			return r < 0x8000
		})

		if len(got) != len(want) {
			t.Fatalf("glyph edges %v, bitmap %v", got, want)
		}

		for i := range got {
			if got[i]-want[i] > 2 || want[i]-got[i] > 2 {
				t.Fatalf("glyph edges %v, bitmap %v", got, want)
			}
		}
	}

	if err := ebiten.RunGame(&zoomGame{check: check}); err != nil {
		t.Fatal(err)
	}
}
