package bitmap_test

import (
	"context"
	"fmt"
	"image"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/skialess/bitmap"
)

const springViewportHTML = `<html><body style="margin:0"><div style="display:flex;flex-direction:column;width:200px;height:300px">
<div id="panel" style="width:100px;height:60px;background:#2563eb"></div>
<div style="width:100px;height:30px;background:#dc2626"></div></div></body></html>`

// TestViewportIsNeverBlankWhileALayoutSpringRuns verifies that incremental
// layout relayouts (as driven by layout springs) never leave bitmap.Viewport blank.
func TestViewportIsNeverBlankWhileALayoutSpringRuns(t *testing.T) {
	ctx := context.Background()
	doc, err := html.Parse([]byte(springViewportHTML))
	if err != nil {
		t.Fatal(err)
	}
	styled, err := css.Apply(ctx, doc, css.Options{
		WidthPx:  700,
		HeightPx: 700,
		Media:    "screen",
	})
	if err != nil {
		t.Fatal(err)
	}
	opts := layout.Options{RetainState: true}
	d, err := layout.DisplayListOptions(ctx, styled, opts)
	if err != nil {
		t.Fatal(err)
	}

	const steps = 20
	for i := 0; i <= steps; i++ {
		h := 60.0 + 10.0*float64(i)/float64(steps)
		overrides := []layout.Override{{
			ElementID: "panel",
			Property:  "height",
			Value:     fmt.Sprintf("%.2fpx", h),
		}}
		patch, err := layout.RelayoutElementWithOverrides(ctx, styled, d, "panel", overrides, opts)
		if err != nil {
			t.Fatal(err)
		}
		if patch != nil && patch.Display != nil {
			d = patch.Display
		}
		img, err := bitmap.Viewport(d, image.Rect(0, 0, 700, 700), 1)
		if err != nil {
			t.Fatal(err)
		}
		if !hasInk(img) {
			t.Fatalf("step %d (height %.2fpx): bitmap.Viewport is blank (ops %d, order %d)", i, h, len(d.Ops), len(d.Order))
		}
	}
}

// hasInk reports whether any sampled pixel is not white.
func hasInk(img image.Image) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y += 2 {
		for x := b.Min.X; x < b.Max.X; x += 2 {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r>>8 < 250 || g>>8 < 250 || bl>>8 < 250 {
				return true
			}
		}
	}

	return false
}
