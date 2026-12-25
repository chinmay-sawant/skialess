package replay

import (
	"context"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// Only a cold renderer warms: a warm one must not shape every run again.
func TestWarmGlyphsOnlyWhenCold(t *testing.T) {
	d, err := testDisplayList(context.Background(), `<p>warm these glyphs</p>`, 200, 100)
	if err != nil {
		t.Fatal(err)
	}

	cold := &Renderer{}
	cold.warmGlyphs(d)

	if len(cold.fonts.faces) == 0 {
		t.Fatal("a cold renderer must shape the text")
	}

	warm := &Renderer{}
	img := ebiten.NewImage(200, 100)
	defer img.Deallocate()
	warm.Draw(img, d, 0, 0)
	warm.fonts.faces = nil
	warm.warmGlyphs(d)

	if len(warm.fonts.faces) != 0 {
		t.Fatal("a renderer with cached runs must skip the pass")
	}
}
