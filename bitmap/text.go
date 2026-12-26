package bitmap

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"

	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/skialess/masking"
)

func paintText(dst *image.NRGBA, op *layout.DisplayOp, cache *faceCache) error {
	if op.Text == "" {
		return nil
	}

	data := op.Font.Bytes()
	if len(data) == 0 || op.Size <= 0 {
		return fmt.Errorf("bitmap: invalid text font or size")
	}

	face := cache.face(data, op.Size)
	if face == nil {
		return fmt.Errorf("bitmap: cannot decode text font")
	}

	content := reorderPreBase(layout.DisplayTransformText(shapedOrPlainText(op), op.TextTransformValue()))
	x, y := origin(op)

	if paintGradientText(dst, op, face, content, x, y) {
		return nil
	}

	paintTextFill(dst, op, face, content, x, y)
	paintTextStroke(dst, op, face, content, x, y)

	return nil
}

// paintTextFill draws the glyphs of one run in the op color, twice one pixel
// apart for fake bold.
func paintTextFill(dst *image.NRGBA, op *layout.DisplayOp, face font.Face, content string, x, y float64) {
	draw := font.Drawer{
		Dst: dst,
		Src: image.NewUniform(color.NRGBA{
			R: channel(op.R), G: channel(op.G), B: channel(op.B), A: channel(op.Opacity()),
		}),
		Face: face,
		Dot: fixed.Point26_6{
			X: fixed.Int26_6(math.Round(x * pxPerPt * fixedPointScale)),
			Y: fixed.Int26_6(math.Round(y * pxPerPt * fixedPointScale)),
		},
	}
	gap := op.TextAutospaceGap() * pxPerPt
	runW := op.W * pxPerPt
	drawString(&draw, content, letterSpacingPx(op), gap, runW, wordSpacingPx(op))

	if layout.DisplayFakeBold(op) {
		draw.Dot = fixed.Point26_6{X: fixed.Int26_6(math.Round(x*pxPerPt*fixedPointScale)) + fixed.I(1), Y: fixed.Int26_6(math.Round(y * pxPerPt * fixedPointScale))}
		drawString(&draw, content, letterSpacingPx(op), gap, runW, wordSpacingPx(op))
	}
}

// shapedOrPlainText returns the run after OpenType substitution when the
// engine offers it (the op carries explicit font features or a language
// override), and the plain op text otherwise. The assertion keeps this painter
// building against engine versions that predate ShapedText.
func shapedOrPlainText(op *layout.DisplayOp) string {
	if shaper, ok := any(op).(interface{ ShapedText() string }); ok {
		return shaper.ShapedText()
	}

	return op.Text
}

// noKernSpacing is a letter spacing too small to move any glyph. It is only
// there so drawSegment draws one glyph per call, which drops the face's pair
// kerning: font.Drawer kerns the glyphs inside one DrawString call only.
const noKernSpacing = 1e-9

// wordSpacingPx is the extra advance after each space in pixels.
func wordSpacingPx(op *layout.DisplayOp) float64 {
	return layout.DisplayWordSpacing(op) * pxPerPt
}

// letterSpacingPx is the letter spacing of op in pixels. A run whose font
// features turn kerning off (font-kerning: none, "kern" 0) gets noKernSpacing
// so it is drawn without pair kerning.
func letterSpacingPx(op *layout.DisplayOp) float64 {
	spacing := op.LetterSpacing * pxPerPt
	if spacing != 0 {
		return spacing
	}

	if features := op.FontFeatures(); features != "" {
		for _, feature := range masking.ParseFontFeatures(features) {
			if feature.Tag == "kern" && feature.Value == 0 {
				return noKernSpacing
			}
		}
	}

	return 0
}
