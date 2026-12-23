package replay

import (
	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/skialess/masking"
)

// prepareAutospace records the text-autospace gap each text op of display
// takes from the text op painted before it, by the bitmap painter's rule. Every
// draw entry point calls it, so chunk, layer and direct paints agree. It
// allocates only for a display that has such a gap.
func (renderer *Renderer) prepareAutospace(display *layout.Display) {
	clear(renderer.autospace)

	if display == nil {
		return
	}

	var prev *layout.DisplayOp

	for _, i := range display.Order {
		if i < 0 || i >= len(display.Ops) {
			continue
		}

		op := &display.Ops[i]
		if op.Kind != layout.DisplayOpText || op.GroupBoundary() != 0 {
			continue
		}

		if gap := masking.LeadingAutospaceGap(prev, op); gap != 0 {
			if renderer.autospace == nil {
				renderer.autospace = make(map[*layout.DisplayOp]float64)
			}

			renderer.autospace[op] = gap
		}

		prev = op
	}
}
