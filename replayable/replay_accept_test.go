package replayable_test

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/skialess/replayable"
)

// acceptDisplay lays source out on a small frame, so each assertion is about
// a real page rather than a hand-built op list.
func acceptDisplay(t *testing.T, source string) *layout.Display {
	t.Helper()

	return displayList(t, source, 320, 240)
}

func acceptKinds(display *layout.Display) map[layout.DisplayKind]int {
	got := map[layout.DisplayKind]int{}

	for _, op := range display.Ops {
		got[op.Kind]++
	}

	return got
}

// TestReplayAcceptsGradientCard is a page that previously fell back: a
// rounded border over a linear gradient. The engine rasterizes the gradient
// to image ops and strokes the border, so the gate must accept both.
func TestReplayAcceptsGradientCard(t *testing.T) {
	t.Parallel()

	display := acceptDisplay(t, `<div style="width:240px;padding:16px;`+
		`border:2px solid #333;border-radius:12px;`+
		`background-image:linear-gradient(to right,#e8f0ff,#ffffff)">`+
		`<h1>Sign in</h1><p>Use your account to continue.</p></div>`)

	if !replayable.Replayable(display) {
		t.Fatal("gradient card should replay")
	}

	kinds := acceptKinds(display)
	if kinds[layout.DisplayOpStrokeRect] == 0 {
		t.Error("no stroke rect for the rounded border")
	}

	if kinds[layout.DisplayOpImage] == 0 {
		t.Error("no image op for the linear gradient")
	}
}

// TestReplayAcceptsPlainFillsAndText covers the base case: solid fills and
// shaped text replay without a raster fallback.
func TestReplayAcceptsPlainFillsAndText(t *testing.T) {
	t.Parallel()

	display := acceptDisplay(t,
		`<div style="width:120px;height:40px;background:#eee"></div>`+
			`<p>plain body copy</p>`)

	if !replayable.Replayable(display) {
		t.Fatal("plain fills and text should replay")
	}

	kinds := acceptKinds(display)
	if kinds[layout.DisplayOpFillRect] == 0 || kinds[layout.DisplayOpText] == 0 {
		t.Fatalf("kinds = %v, want fill and text", kinds)
	}
}
