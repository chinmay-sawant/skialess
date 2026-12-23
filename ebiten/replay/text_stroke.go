package replay

import (
	"image/color"
	"math"
	"strings"

	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/skialess/masking"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// strokeRingPoints is how many offsets one ring of the outline uses.
const strokeRingPoints = 12

// strokeHalfWidthDivisor turns a stroke width into the radius of its centre ring.
// wideStrokeRadius is the radius in pixels above which a smaller inner ring is
// drawn too, and innerRingDivisor sets that inner ring to half the radius.
const (
	strokeHalfWidthDivisor = 2
	wideStrokeRadius       = 1.5
	innerRingDivisor       = 2
)

// textContent is the run as the painters draw it: shaped, which puts Hebrew
// and Arabic in visual order, then text-transform.
func textContent(op *layout.DisplayOp) string {
	content := layout.DisplayTransformText(op.ShapedText(), op.TextTransformValue())
	if op.Font == nil {
		return content
	}
	// Layout measures a character above Latin-1 that the font lacks as '?',
	// so draw that, as the bitmap and PDF painters do.
	return strings.Map(func(r rune) rune {
		if r > 0xFF && op.Font.GlyphID(r) == 0 {
			return '?'
		}
		return r
	}, content)
}

// runSpacing is the extra advances of a run, in pixels.
type runSpacing struct{ letter, gap, word float64 }

func opSpacing(op *layout.DisplayOp) runSpacing {
	return runSpacing{
		letter: op.LetterSpacing * pxPerPt,
		gap:    op.TextAutospaceGap() * pxPerPt,
		word:   layout.DisplayWordSpacing(op) * pxPerPt,
	}
}

// walkSpaced is walkRun with word spacing added after each space.
func walkSpaced(face *text.GoTextFace, content string, spacing runSpacing, draw func(piece string, offset float64)) {
	if spacing.word == 0 {
		walkRun(face, content, spacing.letter, spacing.gap, draw)

		return
	}

	pen := 0.0

	for _, word := range strings.SplitAfter(content, " ") {
		if word == "" {
			continue
		}

		walkRun(face, word, spacing.letter, spacing.gap, func(piece string, offset float64) {
			draw(piece, pen+offset)
		})

		pen += text.Advance(word, face) + spacing.letter*float64(len([]rune(word)))
		if strings.HasSuffix(word, " ") {
			pen += spacing.word
		}
	}
}

// walkPieces calls draw with every piece of a run and its offset, honoring
// tabs, which share the width the run leaves over.
func walkPieces(face *text.GoTextFace, content string, op *layout.DisplayOp, draw func(piece string, offset float64)) {
	spacing := opSpacing(op)
	parts := strings.Split(content, "\t")

	if len(parts) == 1 {
		walkSpaced(face, content, spacing, draw)

		return
	}

	used := 0.0
	for _, part := range parts {
		used += text.Advance(part, face)
	}

	tab := max(0, (op.W*pxPerPt-used)/float64(len(parts)-1))
	pen := 0.0

	for _, part := range parts {
		if part != "" {
			walkSpaced(face, part, spacing, func(piece string, offset float64) {
				draw(piece, pen+offset)
			})
		}

		pen += text.Advance(part, face) + tab
	}
}

// drawTextStroke paints the -webkit-text-stroke outline over the fill. geom
// maps the run's text origin (top of the line) to dst.
func (renderer *Renderer) drawTextStroke(
	dst *ebiten.Image, face *text.GoTextFace, content string, geom ebiten.GeoM, op *layout.DisplayOp,
) {
	_, rgb, ok := op.TextStroke()
	if !ok {
		return
	}

	alpha := elementOpacity(op) * op.TextStrokeAlpha()
	renderer.drawOutline(dst, face, content, geom, op, color.NRGBA{
		R: masking.Channel(rgb[0]), G: masking.Channel(rgb[1]), B: masking.Channel(rgb[2]), A: masking.Channel(alpha),
	})
}

// elementOpacity is the op's opacity without the alpha of its fill color.
func elementOpacity(op *layout.DisplayOp) float64 {
	opacity := op.Opacity()
	if op.Alpha > 0 && op.Alpha < 1 {
		opacity /= float64(op.Alpha)
	}

	return opacity
}

// drawOutline paints the band of half the stroke width either side of the
// glyph edge. Ebiten cannot stroke a glyph path, so the band is every copy of
// the run moved round a circle, less the pixels all the copies share. It is
// built opaque on a scratch layer, so the copies never stack, and laid down
// once in clr.
func (renderer *Renderer) drawOutline(
	dst *ebiten.Image, face *text.GoTextFace, content string, geom ebiten.GeoM, op *layout.DisplayOp,
	clr color.NRGBA,
) {
	width, _, ok := op.TextStroke()
	if !ok || clr.A == 0 {
		return
	}

	spacing := opSpacing(op)
	ink, found := textInkBox(face, content, spacing.letter, spacing.gap)
	if !found {
		return
	}

	// Word spacing and tabs can push ink past the measured box.
	ink.Max.X = max(ink.Max.X, int(math.Ceil(op.W*pxPerPt)))
	radius := width * pxPerPt / strokeHalfWidthDivisor
	rect := deviceBox(ink.Inset(-textFillPad-int(math.Ceil(radius))), &geom).Intersect(dst.Bounds())

	if rect.Empty() {
		return
	}

	local := geom
	local.Translate(-float64(rect.Min.X), -float64(rect.Min.Y))

	layer := renderer.gradText.scratch.get(rect.Dx(), rect.Dy())
	defer renderer.gradText.scratch.put(layer)

	inner := renderer.gradText.scratch.get(rect.Dx(), rect.Dy())
	defer renderer.gradText.scratch.put(inner)

	stamp := renderer.gradText.scratch.get(rect.Dx(), rect.Dy())
	defer renderer.gradText.scratch.put(stamp)

	strike := func(target *ebiten.Image, ring float64, step int) {
		angle := 2 * math.Pi * float64(step) / strokeRingPoints
		walkPieces(face, content, op, func(piece string, offset float64) {
			at := local
			shiftLocal(&at, offset, 0)
			at.Translate(ring*math.Cos(angle), ring*math.Sin(angle))

			options := &text.DrawOptions{}
			options.GeoM = at
			text.Draw(target, piece, face, options)

			if layout.DisplayFakeBold(op) {
				options.GeoM.Translate(1, 0)
				text.Draw(target, piece, face, options)
			}
		})
	}

	rings := []float64{radius}
	if radius > wideStrokeRadius {
		rings = append(rings, radius/innerRingDivisor)
	}

	for _, ring := range rings {
		for step := range strokeRingPoints {
			strike(layer.view, ring, step)
		}
	}

	strike(inner.view, 0, 0)

	for step := range strokeRingPoints {
		stamp.view.Clear()
		strike(stamp.view, radius, step)
		inner.view.DrawImage(stamp.view, &ebiten.DrawImageOptions{Blend: ebiten.BlendDestinationIn})
	}

	layer.view.DrawImage(inner.view, &ebiten.DrawImageOptions{Blend: ebiten.BlendDestinationOut})

	options := &ebiten.DrawImageOptions{GeoM: translateGeo(float64(rect.Min.X), float64(rect.Min.Y))}
	options.ColorScale.ScaleWithColor(clr)
	dst.DrawImage(layer.view, options)
}
