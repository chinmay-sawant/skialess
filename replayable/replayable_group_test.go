package replayable_test

import (
	"testing"

	"github.com/chinmay-sawant/skialess/replayable"
)

// TestReplayRejectsNonSeparableModes pins the blend modes that need channel
// mixing the per-channel compositor cannot do. The bitmap keeps them.
func TestReplayRejectsNonSeparableModes(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"hue", "saturation", "color", "luminosity"} {
		display := acceptDisplay(t, `<div style="width:80px;height:80px;`+
			`background:#369;mix-blend-mode:`+mode+`">x</div>`)

		if replayable.Replayable(display) {
			t.Fatalf("mode %q should not replay", mode)
		}
	}
}

// TestReplayRejectsGroupBandCrossings pins the groups whose members would
// split across the window's paint bands: a z-indexed or fixed member inside a
// blended element cannot buffer into one layer.
func TestReplayRejectsGroupBandCrossings(t *testing.T) {
	t.Parallel()

	zIndexed := acceptDisplay(t, `<div style="width:80px;height:80px;background:#369;`+
		`mix-blend-mode:multiply"><div style="position:relative;z-index:3;`+
		`width:40px;height:40px;background:#f33"></div></div>`)

	if replayable.Replayable(zIndexed) {
		t.Fatal("a z-indexed member should not replay")
	}

	fixed := acceptDisplay(t, `<div style="width:80px;height:80px;background:#369;`+
		`mix-blend-mode:multiply"><div style="position:fixed;left:4px;top:4px;`+
		`width:40px;height:40px;background:#f33"></div></div>`)

	if replayable.Replayable(fixed) {
		t.Fatal("a fixed member should not replay")
	}
}

func TestReplayBackgroundBlendModeSeparability(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"normal", "multiply", "screen", "overlay", "darken", "lighten"} {
		display := acceptDisplay(t, `<div style="width:80px;height:60px;background-color:#f1c40f;`+
			`background-image:linear-gradient(#c0392b,#2980b9);background-blend-mode:`+mode+`"></div>`)
		if !replayable.Replayable(display) {
			t.Fatalf("background-blend-mode %q should replay", mode)
		}
	}

	for _, mode := range []string{"hue", "saturation", "color", "luminosity"} {
		display := acceptDisplay(t, `<div style="width:80px;height:60px;background-color:#f1c40f;`+
			`background-image:linear-gradient(#c0392b,#2980b9);background-blend-mode:`+mode+`"></div>`)
		if replayable.Replayable(display) {
			t.Fatalf("non-separable background-blend-mode %q should not replay", mode)
		}
	}
}

func TestReplayAcceptsFilterBlurAndMaskOriginClip(t *testing.T) {
	t.Parallel()

	blurDisplay := acceptDisplay(t, `<div style="width:80px;height:40px;background:#369;filter:blur(2px)">hello</div>`)
	if !replayable.Replayable(blurDisplay) {
		t.Fatal("filter:blur(2px) should replay")
	}

	maskDisplay := acceptDisplay(t, `<div style="width:80px;height:60px;border:6px solid #000;padding:8px;`+
		`background:#369;mask-image:linear-gradient(#000,transparent);`+
		`mask-origin:padding-box;mask-clip:content-box"></div>`)
	if !replayable.Replayable(maskDisplay) {
		t.Fatal("mask-origin:padding-box + mask-clip:content-box should replay")
	}
}

// Color-matrix and blur filter lists replay on the GPU layer; drop-shadow and
// unknown functions stay on the bitmap painter.
func TestOtherFilterFunctionsFallBack(t *testing.T) {
	t.Parallel()

	for _, filter := range []string{"brightness(0.5)", "blur(2px) sepia(1)", "opacity(0.5)", "invert(100%) hue-rotate(245deg) contrast(107%)"} {
		display := acceptDisplay(t, `<div style="width:8px;height:8px;background:#369;filter:`+filter+`"></div>`)
		if !replayable.Replayable(display) {
			t.Errorf("filter:%s should replay", filter)
		}
	}

	for _, filter := range []string{"drop-shadow(2px 2px red)", "url(#f)"} {
		display := acceptDisplay(t, `<div style="width:8px;height:8px;background:#369;filter:`+filter+`"></div>`)
		if replayable.Replayable(display) {
			t.Errorf("filter:%s should not replay", filter)
		}
	}
}

func TestReplayAcceptsUnresolvedMaskImageLayer(t *testing.T) {
	t.Parallel()

	display := acceptDisplay(t, `<div style="width:40px;height:40px;background:#369;mask-image:url(missing.png)"></div>`)
	if !replayable.Replayable(display) {
		t.Fatal("display with unresolved empty mask image layer should remain replayable")
	}
}
