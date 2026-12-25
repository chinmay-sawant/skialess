package replay

import (
	"math"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// Painted advances must be the measured ones at fractional sizes too.
func TestFractionalSizeAdvances(t *testing.T) {
	op := *shapedOp(t, "font-family:monospace", "@@@@@@@@@@@@@")

	renderer := &Renderer{}

	for _, px := range []float64{7.5, 8.5, 9, 9.5, 10.5, 12} {
		op.Size = px / pxPerPt
		width, _ := text.Measure("@@@@@@@@@@@@@", renderer.textFace(&op), 0)
		// Liberation Mono advances 1229 units of 2048.
		if want := 13 * px * 1229 / 2048; math.Abs(width-want) > 0.2 {
			t.Errorf("%vpx: painted %.2f, measured %.2f", px, width, want)
		}
	}
}
