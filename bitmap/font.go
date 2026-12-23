package bitmap

import (
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"image"
)

type fontDataKey struct {
	ptr *byte
	n   int
}

type faceKey struct {
	ptr  *byte
	n    int
	size float64
}

type faceCache struct {
	parsed map[fontDataKey]*opentype.Font
	faces  map[faceKey]font.Face
}

func newFaceCache() *faceCache {
	return &faceCache{
		parsed: map[fontDataKey]*opentype.Font{},
		faces:  map[faceKey]font.Face{},
	}
}

func (c *faceCache) face(data []byte, size float64) font.Face {
	if len(data) == 0 {
		return nil
	}

	ptr := &data[0]
	key := faceKey{ptr: ptr, n: len(data), size: size}
	if face, ok := c.faces[key]; ok {
		return face
	}

	dkey := fontDataKey{ptr: ptr, n: len(data)}
	parsed, ok := c.parsed[dkey]
	if !ok {
		var err error
		parsed, err = opentype.Parse(data)
		if err != nil {
			c.parsed[dkey] = nil
			c.faces[key] = nil

			return nil
		}
		c.parsed[dkey] = parsed
	}
	if parsed == nil {
		c.faces[key] = nil

		return nil
	}

	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{
		Size: size,
		DPI:  cssDPI,
	})
	if err != nil {
		c.faces[key] = nil

		return nil
	}

	c.faces[key] = questionFace{Face: face, font: parsed}

	return c.faces[key]
}

func (c *faceCache) close() {
	if c == nil {
		return
	}
	for _, face := range c.faces {
		if face != nil {
			_ = face.Close()
		}
	}
}

// questionFace draws '?' for a character above Latin-1 that the font lacks.
// Layout measures it that way and the PDF writer paints the same.
type questionFace struct {
	font.Face
	font *sfnt.Font
}

func (f questionFace) stand(r rune) rune {
	if r <= 0xFF {
		return r
	}

	var buf sfnt.Buffer
	if index, err := f.font.GlyphIndex(&buf, r); err == nil && index == 0 {
		return '?'
	}

	return r
}

func (f questionFace) Glyph(dot fixed.Point26_6, r rune) (image.Rectangle, image.Image, image.Point, fixed.Int26_6, bool) {
	return f.Face.Glyph(dot, f.stand(r))
}

func (f questionFace) GlyphBounds(r rune) (fixed.Rectangle26_6, fixed.Int26_6, bool) {
	return f.Face.GlyphBounds(f.stand(r))
}

func (f questionFace) GlyphAdvance(r rune) (fixed.Int26_6, bool) {
	return f.Face.GlyphAdvance(f.stand(r))
}

func (f questionFace) Kern(left, right rune) fixed.Int26_6 {
	return f.Face.Kern(f.stand(left), f.stand(right))
}
