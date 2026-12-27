package replay

import (
	"sync"

	"github.com/chinmay-sawant/skialess/backdrop"
	"github.com/hajimehoshi/ebiten/v2"
)

var (
	colorMatrixShaderOnce sync.Once
	colorMatrixShaderVal  *ebiten.Shader
	colorMatrixShaderErr  error
)

const colorMatrixShaderSrc = `//kage:unit pixels
package main

var Row0 vec4
var Row1 vec4
var Row2 vec4

func Fragment(dstPos vec4, srcPos vec2, color vec4) vec4 {
	c := imageSrc0At(srcPos)
	if c.a <= 0.0 {
		return vec4(0.0)
	}
	rgb := c.rgb / c.a
	r := clamp(dot(rgb, Row0.xyz)+Row0.w, 0.0, 1.0)
	g := clamp(dot(rgb, Row1.xyz)+Row1.w, 0.0, 1.0)
	b := clamp(dot(rgb, Row2.xyz)+Row2.w, 0.0, 1.0)
	return vec4(r*c.a, g*c.a, b*c.a, c.a)
}
`

func colorMatrixFilterShader() (*ebiten.Shader, error) {
	colorMatrixShaderOnce.Do(func() {
		colorMatrixShaderVal, colorMatrixShaderErr = ebiten.NewShader([]byte(colorMatrixShaderSrc))
	})

	return colorMatrixShaderVal, colorMatrixShaderErr
}

// applyGroupFilterOps applies a group's parsed CSS filter operations in order
// onto layer in place.
func (renderer *Renderer) applyGroupFilterOps(layer *ebiten.Image, ops []backdrop.FilterOp) {
	if layer == nil || len(ops) == 0 {
		return
	}

	for _, op := range ops {
		switch op.Name {
		case "blur":
			if op.Amount > 0 {
				renderer.applyGroupFilterBlur(layer, op.Amount)
			}
		case "opacity":
			// Layout already multiplies filter opacity into descendant paint opacity.
		default:
			if m, ok := backdrop.FilterColorMatrix(op); ok {
				renderer.applyGroupColorMatrix(layer, m)
			}
		}
	}
}

// applyGroupColorMatrix runs one 3x4 RGB color matrix step on layer in place.
func (renderer *Renderer) applyGroupColorMatrix(layer *ebiten.Image, m [3][4]float32) {
	shader, err := colorMatrixFilterShader()
	if err != nil || shader == nil {
		return
	}

	w, h := layer.Bounds().Dx(), layer.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return
	}

	_, _, filtered, ok := renderer.backdrop.acquireScratch(w, h)
	if !ok {
		return
	}

	opts := &ebiten.DrawRectShaderOptions{}
	opts.Images[0] = layer
	opts.Blend = ebiten.BlendCopy
	opts.Uniforms = map[string]any{
		"Row0": [4]float32{m[0][0], m[0][1], m[0][2], m[0][3]},
		"Row1": [4]float32{m[1][0], m[1][1], m[1][2], m[1][3]},
		"Row2": [4]float32{m[2][0], m[2][1], m[2][2], m[2][3]},
	}
	filtered.DrawRectShader(w, h, shader, opts)
	layer.DrawImage(filtered, &ebiten.DrawImageOptions{Blend: ebiten.BlendCopy})
}
