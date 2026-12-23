package bitmap

import (
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

// Layout measures a missing character as '?', so the painter must advance so.
func TestMissingGlyphPaintsAsQuestionMark(t *testing.T) {
	face := newFaceCache().face(goregular.TTF, 12)

	got, _ := face.GlyphAdvance('ह')
	want, _ := face.GlyphAdvance('?')

	if got != want {
		t.Fatalf("advance of a missing glyph = %v, want the '?' advance %v", got, want)
	}
}
