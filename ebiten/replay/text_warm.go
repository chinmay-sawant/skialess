package replay

import (
	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// warmGlyphs uploads the glyphs of every text op before a cold renderer's
// first paint. Painting run by run alternates glyph uploads with draws, and
// Ebiten's OpenGL driver calls glFinish for each upload that follows a draw,
// so a first frame with a few hundred new glyphs waited a few hundred times
// for the pipeline to drain. Uploaded together, ahead of any draw, they wait
// once at most. A renderer that already holds runs skips the pass: the few
// glyphs a later frame adds are not worth shaping every run again.
func (renderer *Renderer) warmGlyphs(d *layout.Display) {
	if !renderer.textRuns.empty() {
		return
	}

	var glyphs []text.LazyGlyph

	for i := range d.Ops {
		op := &d.Ops[i]
		if op.Kind != layout.DisplayOpText || op.Text == "" {
			continue
		}

		face := renderer.textFace(op)
		if face == nil {
			continue
		}

		walkRun(face, textContent(op), op.LetterSpacing*pxPerPt, op.TextAutospaceGap()*pxPerPt, func(piece string, _ float64) {
			glyphs = text.AppendLazyGlyphs(glyphs[:0], piece, face, nil)
			for _, glyph := range glyphs {
				glyph.Image()
			}
		})
	}
}

// empty reports that no run has been baked or declined yet.
func (c *textRasterCache) empty() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return len(c.entries) == 0
}
