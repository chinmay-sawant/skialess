package replay

import (
	_ "embed"
	"image"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/skialess/backdrop"
	"github.com/hajimehoshi/ebiten/v2"
)

//go:embed backdrop_blur.kage
var backdropBlurSource string

//go:embed backdrop_scale.kage
var backdropScaleSource string

var backdropScaleShader struct {
	once   sync.Once
	shader *ebiten.Shader
}

type backdropFilter = backdrop.Filter

// backdropState holds the lazily compiled backdrop blur shader and pooled
// scratch GPU images owned by one Renderer.
type backdropState struct {
	mu      sync.Mutex
	inited  bool
	shader  *ebiten.Shader
	err     error
	scratch [3]*ebiten.Image
	size    image.Point
	sizing  scratchSizing
	// small holds the reduced-size scratch images a large blur runs in.
	small *backdropState

	// horizontalUniforms and verticalUniforms are reused across draws so a
	// frame with a backdrop filter allocates no uniform maps. Only the render
	// loop draws through one renderer, so no lock guards them.
	horizontalUniforms map[string]any
	verticalUniforms   map[string]any
}

const (
	// blurUniformCount is the number of shader uniforms a blur pass sets.
	blurUniformCount = 9
	// scratchShrinkFrames is how many acquires one shrink decision watches.
	scratchShrinkFrames = 120
	// scratchShrinkRatio is how much larger than the window's peak demand the
	// scratch area may be before it is reallocated smaller.
	scratchShrinkRatio = 4
)

// scratchSizing decides when the three backdrop scratch textures grow, shrink,
// or are refused. It is pure state so aspect-ratio swings and the
// MaxImageSize clamp are testable without a GPU.
type scratchSizing struct {
	frames       int
	peakW, peakH int
	peakArea     int
}

// plan answers for one acquire of a w by h sample while the textures hold
// current. It returns the size the textures must have, and ok false when the
// request cannot be served (empty, or beyond maxEdge).
func (s *scratchSizing) plan(current image.Point, w, h, maxEdge int) (image.Point, bool) {
	if w <= 0 || h <= 0 || w > maxEdge || h > maxEdge {
		return current, false
	}

	s.frames++
	s.peakW, s.peakH = max(s.peakW, w), max(s.peakH, h)
	s.peakArea = max(s.peakArea, w*h)

	target := current
	if current.X < w || current.Y < h {
		target = image.Pt(min(max(current.X, w), maxEdge), min(max(current.Y, h), maxEdge))
	}

	if s.frames >= scratchShrinkFrames {
		if target.X*target.Y > scratchShrinkRatio*s.peakArea {
			target = image.Pt(s.peakW, s.peakH)
		}
		s.frames, s.peakW, s.peakH, s.peakArea = 0, 0, 0, 0
	}

	return target, true
}

func (b *backdropState) getShader() (*ebiten.Shader, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.inited {
		b.shader, b.err = ebiten.NewShader([]byte(backdropBlurSource))
		b.inited = true
	}
	return b.shader, b.err
}

func (b *backdropState) acquireScratch(w, h int) (src, horiz, filt *ebiten.Image, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	edge := ebiten.MaxImageSize()
	if edge <= 0 {
		// No running game reports no limit; leave the request unclamped.
		edge = math.MaxInt32
	}
	target, ok := b.sizing.plan(b.size, w, h, edge)
	if !ok {
		return nil, nil, nil, false
	}

	if b.scratch[0] == nil || target != b.size {
		for i, img := range b.scratch {
			if img != nil {
				img.Deallocate()
				b.scratch[i] = nil
			}
		}
		opts := &ebiten.NewImageOptions{Unmanaged: true}
		for i := range b.scratch {
			b.scratch[i] = ebiten.NewImageWithOptions(image.Rect(0, 0, target.X, target.Y), opts)
		}
		b.size = target
	}

	if b.size.X == w && b.size.Y == h {
		return b.scratch[0], b.scratch[1], b.scratch[2], true
	}
	sub := image.Rect(0, 0, w, h)
	s0, ok0 := b.scratch[0].SubImage(sub).(*ebiten.Image)
	s1, ok1 := b.scratch[1].SubImage(sub).(*ebiten.Image)
	s2, ok2 := b.scratch[2].SubImage(sub).(*ebiten.Image)
	if !ok0 || !ok1 || !ok2 {
		return nil, nil, nil, false
	}
	return s0, s1, s2, true
}

// blurUniforms fills the reused uniform map held in slot and returns it.
func (b *backdropState) blurUniforms(slot *map[string]any, radius, axis, saturation, refraction, boxX, boxY, boxW, boxH, cornerRadius float32) map[string]any {
	m := *slot
	if m == nil {
		m = make(map[string]any, blurUniformCount)
		*slot = m
	}
	m["Radius"], m["Axis"], m["Saturation"], m["Refraction"] = radius, axis, saturation, refraction
	m["BoxX"], m["BoxY"], m["BoxW"], m["BoxH"], m["CornerRadius"] = boxX, boxY, boxW, boxH, cornerRadius

	return m
}

func (b *backdropState) smallScratch() *backdropState {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.small == nil {
		b.small = &backdropState{}
	}
	return b.small
}

func (b *backdropState) releaseScratch() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.small != nil {
		b.small.releaseScratch()
	}
	for i, img := range b.scratch {
		if img != nil {
			img.Deallocate()
			b.scratch[i] = nil
		}
	}
	b.size = image.Point{}
	b.sizing = scratchSizing{}
}

func (b *backdropState) close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.small != nil {
		b.small.close()
		b.small = nil
	}
	for i, img := range b.scratch {
		if img != nil {
			img.Deallocate()
			b.scratch[i] = nil
		}
	}
	b.size = image.Point{}
	b.sizing = scratchSizing{}
	if b.shader != nil {
		b.shader.Deallocate()
		b.shader = nil
	}
	b.err = nil
	b.inited = false
}

func parseBackdropFilter(value string) (backdropFilter, bool) {
	return backdrop.Parse(value)
}

func (renderer *Renderer) backdropFilterShader() (*ebiten.Shader, error) {
	return renderer.backdrop.getShader()
}

func backdropFilterShader() (*ebiten.Shader, error) {
	return defaultRenderer.backdropFilterShader()
}

func (renderer *Renderer) applyBackdropFilter(
	dst *ebiten.Image,
	display *layout.Display,
	node *groupNode,
	base [2]float64,
) {
	if dst == nil || display == nil || node == nil || !node.hasBackdrop || !node.hasBackdropBox {
		return
	}

	filterBox := translatedBackdropBox(node.backdropBox, base)
	if renderer.drawRetained(dst, node, filterBox) {
		return
	}

	paintBox := filterBox.Intersect(dst.Bounds())
	if !paintBox.Empty() {
		renderer.filterBackdrop(dst, node, filterBox, paintBox, nil)
	}
}

// filterBackdrop filters what dst shows behind node. The pixels of paintBox go
// to the top left corner of out, or back to dst when out is nil.
func (renderer *Renderer) filterBackdrop(
	dst *ebiten.Image, node *groupNode, filterBox, paintBox image.Rectangle, out *ebiten.Image,
) bool {
	shader, err := renderer.backdropFilterShader()
	if err != nil || shader == nil {
		return false
	}

	// CSS blur() is the Gaussian standard deviation. The shader's Radius is
	// the 3-sigma tap support, same as filter:blur. Passing BlurPx through
	// unchanged paints about one third of the requested frost.
	radius := backdropBlurShaderRadius(node.backdrop.BlurPx)
	refraction := node.backdrop.RefractionPx
	sample := backdropSample(node, paintBox, dst.Bounds())
	if sample.Empty() {
		return false
	}

	backdrop, horizontal, filtered, ok := renderer.backdrop.acquireScratch(sample.Dx(), sample.Dy())
	if !ok {
		return false
	}

	renderer.retained.stats.Filters++
	renderer.retained.stats.FilterPx += filterPassPixels(sample.Size(), paintBox.Size(), radius, out != nil)

	// A reduced blur reads dst itself. The final pass then needs the copy only
	// where it leaves the corners of the box alone.
	factor := backdropDownscale(radius)
	if factor == 1 {
		copyRegion(backdrop, dst, sample, sample)
	} else {
		for _, corner := range boxCorners(filterBox, node.backdropRadius) {
			copyRegion(backdrop, dst, corner.Intersect(sample), sample)
		}
	}

	boxX, boxY := float32(filterBox.Min.X-sample.Min.X), float32(filterBox.Min.Y-sample.Min.Y)
	boxW, boxH := float32(filterBox.Dx()), float32(filterBox.Dy())
	cornerRadius := float32(node.backdropRadius)
	if cornerRadius < 0 {
		cornerRadius = 0
	}

	// A large blur runs on a shrunken copy. The final pass then adds the
	// saturation, refraction and rounded box at full size, without blurring.
	blurred, finalRadius := backdrop, float32(radius)
	if factor > 1 {
		behind, ok := dst.SubImage(sample).(*ebiten.Image)
		if !ok || !renderer.blurReduced(horizontal, behind, shader, radius, factor) {
			return false
		}
		blurred, finalRadius = horizontal, 0
	} else {
		horizontalOptions := &ebiten.DrawRectShaderOptions{}
		horizontalOptions.Images[0] = backdrop
		horizontalOptions.Blend = ebiten.BlendCopy
		horizontalOptions.Uniforms = renderer.backdrop.blurUniforms(&renderer.backdrop.horizontalUniforms,
			float32(radius), 0, 1, 0, boxX, boxY, boxW, boxH, cornerRadius)
		horizontal.DrawRectShader(sample.Dx(), sample.Dy(), shader, horizontalOptions)
		blurred = horizontal
	}

	verticalOptions := &ebiten.DrawRectShaderOptions{}
	verticalOptions.Images[0] = blurred
	verticalOptions.Images[1] = backdrop
	verticalOptions.Blend = ebiten.BlendCopy
	verticalOptions.Uniforms = renderer.backdrop.blurUniforms(&renderer.backdrop.verticalUniforms,
		finalRadius, 1, float32(node.backdrop.Saturation), float32(refraction), boxX, boxY, boxW, boxH, cornerRadius)

	if out != nil {
		verticalOptions.GeoM.Translate(float64(sample.Min.X-paintBox.Min.X), float64(sample.Min.Y-paintBox.Min.Y))
		out.DrawRectShader(sample.Dx(), sample.Dy(), shader, verticalOptions)

		return true
	}

	filtered.DrawRectShader(sample.Dx(), sample.Dy(), shader, verticalOptions)

	filterRegion := image.Rect(
		paintBox.Min.X-sample.Min.X,
		paintBox.Min.Y-sample.Min.Y,
		paintBox.Max.X-sample.Min.X,
		paintBox.Max.Y-sample.Min.Y,
	)
	filteredSurface, ok := filtered.SubImage(filterRegion).(*ebiten.Image)
	if !ok {
		return false
	}
	drawFiltered := &ebiten.DrawImageOptions{}
	drawFiltered.GeoM.Translate(float64(paintBox.Min.X), float64(paintBox.Min.Y))
	drawFiltered.Blend = ebiten.BlendCopy
	dst.DrawImage(filteredSurface, drawFiltered)

	return true
}

// copyRegion copies region of dst into the scratch image that holds sample.
func copyRegion(scratch, dst *ebiten.Image, region, sample image.Rectangle) {
	part, ok := dst.SubImage(region).(*ebiten.Image)
	if region.Empty() || !ok {
		return
	}

	opts := &ebiten.DrawImageOptions{Blend: ebiten.BlendCopy}
	opts.GeoM.Translate(float64(region.Min.X-sample.Min.X), float64(region.Min.Y-sample.Min.Y))
	scratch.DrawImage(part, opts)
}

// boxCorners returns the squares of box that its rounded corners cut into.
func boxCorners(box image.Rectangle, radius float64) []image.Rectangle {
	if radius <= 0 {
		return nil
	}

	side := int(math.Ceil(radius)) + 1
	if 2*side >= min(box.Dx(), box.Dy()) {
		return []image.Rectangle{box}
	}

	size := image.Pt(side, side)

	return []image.Rectangle{
		{Min: box.Min, Max: box.Min.Add(size)},
		{Min: image.Pt(box.Max.X-side, box.Min.Y), Max: image.Pt(box.Max.X, box.Min.Y+side)},
		{Min: image.Pt(box.Min.X, box.Max.Y-side), Max: image.Pt(box.Min.X+side, box.Max.Y)},
		{Min: box.Max.Sub(size), Max: box.Max},
	}
}

// filterPassPixels is the number of pixels the passes of filterBackdrop write.
func filterPassPixels(sample, box image.Point, radius float64, kept bool) int {
	whole, total := sample.X*sample.Y, 0

	if factor := backdropDownscale(radius); factor > 1 {
		if factor == 4 {
			total += ((sample.X + 1) / 2) * ((sample.Y + 1) / 2)
		}

		// Shrink, blur twice, and scale back up.
		total += 3*((sample.X+factor-1)/factor)*((sample.Y+factor-1)/factor) + whole
	} else {
		total += 2 * whole // the copy of the backdrop, and the horizontal blur
	}

	if kept {
		return total + box.X*box.Y
	}

	return total + whole + box.X*box.Y
}

// HasBackdropFilter reports whether the display has any backdrop-filter
// groups. Their output depends on other painted operations, so a host that
// cannot track those dependencies must replay the full display after damage.
func (renderer *Renderer) HasBackdropFilter(display *layout.Display) bool {
	if display == nil {
		return false
	}
	for i := range display.Ops {
		if group := display.Ops[i].Group(); group != nil && group.BackdropFilter != "" {
			return true
		}
	}

	return false
}

func translatedBackdropBox(box image.Rectangle, base [2]float64) image.Rectangle {
	return image.Rect(
		int(math.Floor(float64(box.Min.X)+base[0])),
		int(math.Floor(float64(box.Min.Y)+base[1])),
		int(math.Ceil(float64(box.Max.X)+base[0])),
		int(math.Ceil(float64(box.Max.Y)+base[1])),
	)
}

const (
	// filterBlurSigmaScale maps a CSS blur() standard deviation (sigma) to the
	// 3-sigma tap support radius expected by backdrop_blur.kage.
	filterBlurSigmaScale = 3
	// maxFilterBlurRadius caps the filter:blur shader tap radius in CSS pixels.
	maxFilterBlurRadius = 64
	// maxBackdropBlurPx is the backdrop.Parse blur cap. Backdrop shader support
	// is three times that, so blur(34px) stays sigma 34 instead of sharing the
	// filter:blur tap cap.
	maxBackdropBlurPx = 64
	// ptToPx converts CSS points to CSS pixels at 96 DPI.
	ptToPx = 96.0 / 72.0
)

// parseFilterBlur extracts the blur(<length>) radius in CSS pixels from a CSS
// filter function list. Returns (0, false) when no positive blur is present.
func parseFilterBlur(value string) (float64, bool) {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "none") {
		return 0, false
	}

	var radius float64
	for value != "" {
		value = strings.TrimSpace(value)
		open := strings.IndexByte(value, '(')
		if open <= 0 {
			break
		}
		closeIdx := strings.IndexByte(value[open+1:], ')')
		if closeIdx < 0 {
			break
		}
		closeIdx += open + 1
		name := strings.ToLower(strings.TrimSpace(value[:open]))
		arg := strings.TrimSpace(value[open+1 : closeIdx])
		if name == "blur" {
			if px, ok := parseFilterBlurLength(arg); ok && px > 0 {
				radius = math.Hypot(radius, px)
			}
		}
		value = value[closeIdx+1:]
	}

	if radius <= 0 {
		return 0, false
	}
	return math.Min(radius, maxFilterBlurRadius), true
}

func parseFilterBlurLength(arg string) (float64, bool) {
	arg = strings.TrimSpace(strings.ToLower(arg))
	if arg == "" || arg == "0" {
		return 0, true
	}
	scale := 1.0
	switch {
	case strings.HasSuffix(arg, "px"):
		arg = strings.TrimSpace(strings.TrimSuffix(arg, "px"))
	case strings.HasSuffix(arg, "pt"):
		arg = strings.TrimSpace(strings.TrimSuffix(arg, "pt"))
		scale = ptToPx
	default:
		return 0, false
	}
	n, err := strconv.ParseFloat(arg, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
		return 0, false
	}
	return n * scale * zoomScale(), true
}

func filterBlurShaderRadius(blurPx float64) float64 {
	return math.Min(blurPx*filterBlurSigmaScale, maxFilterBlurRadius)
}

func backdropBlurShaderRadius(blurPx float64) float64 {
	if blurPx <= 0 {
		return 0
	}
	return math.Min(blurPx*filterBlurSigmaScale, maxBackdropBlurPx*filterBlurSigmaScale)
}

func filterBlurPad(blurPx float64) int {
	return int(math.Ceil(filterBlurShaderRadius(blurPx))) + 1
}

// applyGroupFilterBlur runs the 2-pass Gaussian blur shader on layer in place.
func (renderer *Renderer) applyGroupFilterBlur(layer *ebiten.Image, blurPx float64) {
	if layer == nil || blurPx <= 0 {
		return
	}
	shader, err := renderer.backdropFilterShader()
	if err != nil || shader == nil {
		return
	}
	w, h := layer.Bounds().Dx(), layer.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return
	}
	_, horizontal, filtered, ok := renderer.backdrop.acquireScratch(w, h)
	if !ok {
		return
	}

	shaderRadius := float32(filterBlurShaderRadius(blurPx))
	boxW, boxH := float32(w), float32(h)

	horizontalOptions := &ebiten.DrawRectShaderOptions{}
	horizontalOptions.Images[0] = layer
	horizontalOptions.Blend = ebiten.BlendCopy
	horizontalOptions.Uniforms = renderer.backdrop.blurUniforms(&renderer.backdrop.horizontalUniforms,
		shaderRadius, 0, 1, 0, 0, 0, boxW, boxH, 0)
	horizontal.DrawRectShader(w, h, shader, horizontalOptions)

	verticalOptions := &ebiten.DrawRectShaderOptions{}
	verticalOptions.Images[0] = horizontal
	verticalOptions.Images[1] = layer
	verticalOptions.Blend = ebiten.BlendCopy
	verticalOptions.Uniforms = renderer.backdrop.blurUniforms(&renderer.backdrop.verticalUniforms,
		shaderRadius, 1, 1, 0, 0, 0, boxW, boxH, 0)
	filtered.DrawRectShader(w, h, shader, verticalOptions)

	layer.DrawImage(filtered, &ebiten.DrawImageOptions{Blend: ebiten.BlendCopy})
}

// backdropDownscale is how many times smaller a blur of this tap radius can
// run. The blur hides the lost detail, and the cost falls with the square.
func backdropDownscale(radius float64) int {
	switch {
	case radius >= 48:
		return 4
	case radius >= 12:
		return 2
	default:
		return 1
	}
}

// blurReduced blurs src on a copy 1/factor its size and writes the result,
// scaled back up, into dst. dst and src have the same size.
func (renderer *Renderer) blurReduced(
	dst, src *ebiten.Image, shader *ebiten.Shader, radius float64, factor int,
) bool {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	sw, sh := (w+factor-1)/factor, (h+factor-1)/factor
	small, horizontal, filtered, ok := renderer.backdrop.smallScratch().acquireScratch(sw, sh)
	if !ok {
		return false
	}

	// Halve in steps: one linear sample covers only two source pixels a side.
	from := src
	if factor == 4 {
		half := image.Rect(0, 0, (w+1)/2, (h+1)/2)
		drawScaled(dst.SubImage(half).(*ebiten.Image), from)
		from = dst.SubImage(half).(*ebiten.Image)
	}
	drawScaled(small, from)

	scaleX, scaleY := float64(sw)/float64(w), float64(sh)/float64(h)
	boxW, boxH := float32(sw), float32(sh)
	horizontalOptions := &ebiten.DrawRectShaderOptions{}
	horizontalOptions.Images[0] = small
	horizontalOptions.Blend = ebiten.BlendCopy
	horizontalOptions.Uniforms = renderer.backdrop.blurUniforms(&renderer.backdrop.horizontalUniforms,
		float32(radius*scaleX), 0, 1, 0, 0, 0, boxW, boxH, 0)
	horizontal.DrawRectShader(sw, sh, shader, horizontalOptions)

	verticalOptions := &ebiten.DrawRectShaderOptions{}
	verticalOptions.Images[0] = horizontal
	verticalOptions.Images[1] = small
	verticalOptions.Blend = ebiten.BlendCopy
	verticalOptions.Uniforms = renderer.backdrop.blurUniforms(&renderer.backdrop.verticalUniforms,
		float32(radius*scaleY), 1, 1, 0, 0, 0, boxW, boxH, 0)
	filtered.DrawRectShader(sw, sh, shader, verticalOptions)

	drawScaled(dst, filtered)

	return true
}

// drawScaled stretches src over the whole of dst with linear sampling that
// repeats the edge of src.
func drawScaled(dst, src *ebiten.Image) {
	backdropScaleShader.once.Do(func() {
		if shader, err := ebiten.NewShader([]byte(backdropScaleSource)); err == nil {
			backdropScaleShader.shader = shader
		}
	})

	to, from := dst.Bounds(), src.Bounds()

	if backdropScaleShader.shader == nil {
		op := &ebiten.DrawImageOptions{Blend: ebiten.BlendCopy, Filter: ebiten.FilterLinear}
		op.GeoM.Scale(float64(to.Dx())/float64(from.Dx()), float64(to.Dy())/float64(from.Dy()))
		dst.DrawImage(src, op)

		return
	}

	corner := func(x, y float32) ebiten.Vertex {
		return ebiten.Vertex{
			DstX: float32(to.Min.X) + x*float32(to.Dx()), DstY: float32(to.Min.Y) + y*float32(to.Dy()),
			SrcX: float32(from.Min.X) + x*float32(from.Dx()), SrcY: float32(from.Min.Y) + y*float32(from.Dy()),
			ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1,
		}
	}
	options := &ebiten.DrawTrianglesShaderOptions{Blend: ebiten.BlendCopy}
	options.Images[0] = src
	dst.DrawTrianglesShader(
		[]ebiten.Vertex{corner(0, 0), corner(1, 0), corner(0, 1), corner(1, 1)},
		[]uint16{0, 1, 2, 1, 2, 3}, backdropScaleShader.shader, options)
}
