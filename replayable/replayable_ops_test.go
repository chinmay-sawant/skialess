package replayable

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

func TestReplayableAcceptsRoundedStroke(t *testing.T) {
	t.Parallel()

	display := &layout.Display{
		Ops: []layout.DisplayOp{{Kind: layout.DisplayOpStrokeRect, Radius: 4}},
	}

	if !Replayable(display) {
		t.Fatal("rounded stroke should replay")
	}
}

// A square masked stroke replays. A rounded one does not: the replay painter
// draws its sides straight, and the bitmap painter keeps the corner arcs.
func TestReplayableMaskedStroke(t *testing.T) {
	t.Parallel()

	for radius, want := range map[float64]bool{0: true, 4: false} {
		display := &layout.Display{
			Ops: []layout.DisplayOp{
				{Kind: layout.DisplayOpStrokeRect, Radius: radius, StrokeMask: 1},
			},
		}

		if Replayable(display) != want {
			t.Fatalf("radius %v: replayable = %v, want %v", radius, !want, want)
		}
	}
}

func TestReplayableAcceptsEllipticalStroke(t *testing.T) {
	t.Parallel()

	display := &layout.Display{
		Ops: []layout.DisplayOp{
			{Kind: layout.DisplayOpStrokeRect, Radius: 4, RadiusY: 2},
		},
	}

	if !Replayable(display) {
		t.Fatal("elliptical stroke should replay")
	}
}

func TestReplayableRejectsUnknownStrokeMask(t *testing.T) {
	t.Parallel()

	display := &layout.Display{
		Ops: []layout.DisplayOp{
			{Kind: layout.DisplayOpStrokeRect, Radius: 4, StrokeMask: 16},
		},
	}

	if Replayable(display) {
		t.Fatal("unknown mask should not replay")
	}
}

func TestReplayableRejectsImageWithoutBytes(t *testing.T) {
	t.Parallel()

	display := &layout.Display{
		Ops: []layout.DisplayOp{{Kind: layout.DisplayOpImage}},
	}

	if Replayable(display) {
		t.Fatal("image without bytes should not replay")
	}
}
