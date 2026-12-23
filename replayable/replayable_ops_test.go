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

// Both square and rounded masked strokes replay now that the GPU painter
// traces rounded corner arcs on masked borders.
func TestReplayableMaskedStroke(t *testing.T) {
	t.Parallel()

	for _, radius := range []float64{0, 4} {
		display := &layout.Display{
			Ops: []layout.DisplayOp{
				{Kind: layout.DisplayOpStrokeRect, Radius: radius, StrokeMask: 1},
			},
		}

		if !Replayable(display) {
			t.Fatalf("radius %v: masked stroke should replay", radius)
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
