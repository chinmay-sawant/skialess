package replay

import (
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/hajimehoshi/ebiten/v2"
)

// maxRetainedPanePixels bounds the blurred backdrops one renderer keeps, 32 MiB
// of texture. A pane that does not fit is filtered again on every paint.
const maxRetainedPanePixels = 8 << 20

// BackdropFrame is one viewport of a page with backdrop-filter panes. Dx and Dy
// move the page, and operations at or above PinZ move by PinDx and PinDy.
type BackdropFrame struct {
	Display      *layout.Display
	Background   color.Color
	Dx, Dy       float64
	PinDx, PinDy float64
	PinZ         int
	Damage       []image.Rectangle
}

// BackdropStats counts the work of DrawBackdropFrame since the last reset.
type BackdropStats struct {
	// Full and Partial count frames that painted the viewport or only damage.
	Full, Partial int
	// PaintPx is the area of dst those frames painted.
	PaintPx int
	// Filters counts backdrops that were filtered, and FilterPx the pixels the
	// filter passes wrote. Reuses counts backdrops served from a kept texture.
	Filters, FilterPx, Reuses int
	// RetainedPx is the area of the kept textures.
	RetainedPx int
}

// retainedPane keeps the filtered backdrop of one pane. sig describes everything
// that was painted behind it, and box is where the filtered pixels go.
type retainedPane struct {
	img   *ebiten.Image
	box   image.Rectangle
	sig   uint64
	valid bool
}

// currentPane is one pane of the frame being painted. box is empty when the
// pane is outside the viewport. keep is false for a pane whose surroundings
// have no signature.
type currentPane struct {
	node *groupNode
	box  image.Rectangle
	sig  uint64
	keep bool
}

// backdropRetainer holds the panes of the last frame. current and dst are set
// only while DrawBackdropFrame paints, so every other draw filters as before.
type backdropRetainer struct {
	panes   []retainedPane
	current []currentPane
	dst     *ebiten.Image
	stats   BackdropStats
	// spread tells that the last frame had a group clipsExactly rejects. What
	// it painted reaches past the boxes of its operations.
	spread bool
}

// BackdropStats returns the counters of DrawBackdropFrame.
func (renderer *Renderer) BackdropStats() BackdropStats {
	stats := renderer.retained.stats
	for i := range renderer.retained.panes {
		if img := renderer.retained.panes[i].img; img != nil {
			stats.RetainedPx += img.Bounds().Dx() * img.Bounds().Dy()
		}
	}

	return stats
}

// ResetBackdropStats zeroes the counters of DrawBackdropFrame.
func (renderer *Renderer) ResetBackdropStats() { renderer.retained.stats = BackdropStats{} }

// ReleaseBackdrops drops the blurred backdrops DrawBackdropFrame keeps. Call it
// when the page on screen has no backdrop-filter any more.
func (renderer *Renderer) ReleaseBackdrops() { renderer.retained.release(0) }

// release drops every pane from index from on.
func (r *backdropRetainer) release(from int) {
	if from >= len(r.panes) {
		return
	}

	for i := from; i < len(r.panes); i++ {
		r.panes[i].drop()
	}

	r.panes = r.panes[:from]
	if from == 0 {
		r.panes, r.current = nil, nil
	}
}

// prepare lines the kept panes up with the current ones before a whole paint. A
// pane outside the viewport needs no texture, and one without a signature may
// not keep any.
func (r *backdropRetainer) prepare() {
	r.release(len(r.current))

	for len(r.panes) < len(r.current) {
		r.panes = append(r.panes, retainedPane{})
	}

	for i := range r.current {
		if want := &r.current[i]; !want.keep || want.box.Empty() {
			r.panes[i].drop()
			r.panes[i].sig, r.panes[i].valid = want.sig, want.keep
		}
	}
}

// surface returns the texture of pane at for a filter box seen through a
// viewport of size view, or nil when the kept textures would take too much. Its
// size does not depend on the scroll offset, so scrolling keeps the texture.
func (r *backdropRetainer) surface(at int, filterBox image.Rectangle, view image.Point) *ebiten.Image {
	pane := &r.panes[at]
	size := image.Pt(min(filterBox.Dx(), view.X), min(filterBox.Dy(), view.Y))

	if pane.img != nil && pane.img.Bounds().Size() == size {
		return pane.img
	}

	pane.drop()

	total := size.X * size.Y
	for i := range r.panes {
		if img := r.panes[i].img; img != nil {
			total += img.Bounds().Dx() * img.Bounds().Dy()
		}
	}

	if total > maxRetainedPanePixels {
		return nil
	}

	pane.img = ebiten.NewImageWithOptions(image.Rectangle{Max: size}, &ebiten.NewImageOptions{Unmanaged: true})

	return pane.img
}

func (p *retainedPane) drop() {
	if p.img != nil {
		p.img.Deallocate()
	}

	*p = retainedPane{}
}

// DrawBackdropFrame paints one viewport of a page with backdrop filters and
// keeps every blurred backdrop. The next frame filters a pane again only when
// something behind it changed.
//
// frame.Damage lists the parts of dst that differ from the last frame this
// renderer painted into dst, and is empty when dst has to be painted whole. Only
// the damage is repainted when every kept backdrop is still right, because then
// no pixel outside it can differ. It reports whether it did that.
func (renderer *Renderer) DrawBackdropFrame(dst *ebiten.Image, frame BackdropFrame) bool {
	if dst == nil || frame.Display == nil {
		return false
	}

	renderer.prepareAutospace(frame.Display)

	retained := &renderer.retained
	defer func() {
		retained.dst = nil
		clear(retained.current)
		retained.current = retained.current[:0]
	}()

	damageOnly := renderer.scanPanes(dst, &frame) && len(frame.Damage) > 0
	if damageOnly {
		for _, rect := range frame.Damage {
			rect = rect.Intersect(dst.Bounds())
			if rect.Empty() {
				continue
			}

			clip, ok := renderer.clipImage(dst, rect)
			if !ok {
				continue
			}

			renderer.paintBackdropRegion(clip, &frame)
			retained.stats.PaintPx += rect.Dx() * rect.Dy()
		}

		retained.stats.Partial++

		return true
	}

	retained.prepare()
	renderer.paintBackdropRegion(dst, &frame)
	retained.stats.PaintPx += dst.Bounds().Dx() * dst.Bounds().Dy()
	retained.stats.Full++

	return false
}

func (renderer *Renderer) paintBackdropRegion(dst *ebiten.Image, frame *BackdropFrame) {
	dst.Clear()
	dst.Fill(frame.Background)

	renderer.retained.dst = dst
	renderer.DrawVisiblePinned(dst, frame.Display, frame.Dx, frame.Dy, frame.PinZ, frame.PinDx, frame.PinDy)
}

// scanPanes lists the panes of the frame with their signatures. It reports
// whether every kept backdrop still matches, and whether the page can be
// painted one part at a time at all.
func (renderer *Renderer) scanPanes(dst *ebiten.Image, frame *BackdropFrame) bool {
	retained := &renderer.retained
	retained.current = retained.current[:0]

	plan := renderer.chunkPlanFor(frame.Display)
	if plan == nil {
		retained.spread = true

		return false
	}

	scan := paneScan{renderer: renderer, frame: frame, bounds: dst.Bounds(), items: plan.items}
	spread := false
	current := !retained.spread

	for i := range plan.items {
		node := plan.items[i].group
		if node == nil {
			continue
		}

		spread = spread || !clipsExactly(node)

		if !node.hasBackdrop || !node.hasBackdropBox {
			continue
		}

		pane := scan.pane(node, i)
		at := len(retained.current)
		retained.current = append(retained.current, pane)

		current = current && pane.keep && at < len(retained.panes) &&
			retained.panes[at].valid && retained.panes[at].sig == pane.sig
	}

	retained.spread = spread

	return current && !spread && len(retained.current) > 0 && len(retained.current) == len(retained.panes)
}

// clipsExactly reports whether part of a group can be painted alone. A filter
// reads its layer around each pixel, and a pane inside a layer reads that layer,
// so both need the whole of it.
func clipsExactly(node *groupNode) bool {
	if node.hasFilterBlur || len(node.filterOps) > 0 {
		return false
	}

	for i := range node.items {
		child := node.items[i].child
		if child != nil && (child.hasBackdrop || !clipsExactly(child)) {
			return false
		}
	}

	return true
}

// paneScan computes the signatures of one frame.
type paneScan struct {
	renderer *Renderer
	frame    *BackdropFrame
	items    []chunkPaint
	bounds   image.Rectangle
}

// offset is the translation DrawVisiblePinned paints op at.
func (s *paneScan) offset(op *layout.DisplayOp) (float64, float64) {
	switch {
	case op.Fixed:
		return 0, 0
	case s.frame.PinZ > 0 && op.ZIndexSet && int(op.ZIndex) >= s.frame.PinZ:
		return s.frame.PinDx, s.frame.PinDy
	default:
		return s.frame.Dx, s.frame.Dy
	}
}

func (s *paneScan) touches(op *layout.DisplayOp, area image.Rectangle) bool {
	dx, dy := s.offset(op)

	return opTouches(op, s.frame.Display.PointsPerPixel, visibleRect(area, dx, dy))
}

// pane describes the pane painted by item at. Its signature covers the filter,
// the place, the page background and every operation painted earlier that
// reaches the area the filter reads.
func (s *paneScan) pane(node *groupNode, at int) currentPane {
	display := s.frame.Display

	h := mixF(fnvOffsetBasis, pxPerPt)
	h = mixF(h, display.PointsPerPixel)
	h = mixF(h, display.PixelPerPoint)
	h = mixRect(h, s.bounds)

	r, g, b, a := s.frame.Background.RGBA()
	h = mix64(mix64(mix64(mix64(h, uint64(r)), uint64(g)), uint64(b)), uint64(a))

	base, visible := firstPick(node, func(op *layout.DisplayOp) (float64, float64, bool) {
		dx, dy := s.offset(op)

		return dx, dy, s.touches(op, s.bounds)
	})
	if !visible && node.backdropMark != nil && s.touches(node.backdropMark, s.bounds) {
		base[0], base[1] = s.offset(node.backdropMark)
		visible = true
	}

	if !visible {
		return currentPane{node: node, sig: h, keep: true}
	}

	filterBox := translatedBackdropBox(node.backdropBox, base)
	box := filterBox.Intersect(s.bounds)
	area := backdropSample(node, box, s.bounds)

	h = mixRect(mixRect(h, filterBox), area)
	h = mixPaneStyle(h, node)

	keep := true

	for i := range s.items[:at] {
		item := &s.items[i]

		switch {
		case item.group != nil:
			var ok bool

			h, ok = s.mixBehind(h, item.group, area)
			keep = keep && ok
		case item.run != nil:
			for _, op := range item.run.ops {
				h = s.mixOp(h, op, area, false)
			}
		case item.op != nil:
			h = s.mixOp(h, item.op, area, false)
		}
	}

	return currentPane{node: node, box: box, sig: h, keep: keep}
}

// mixPaneStyle folds the settings that turn a backdrop into filtered pixels.
func mixPaneStyle(h uint64, node *groupNode) uint64 {
	for _, v := range [4]float64{
		node.backdrop.BlurPx, node.backdrop.Saturation, node.backdrop.RefractionPx, node.backdropRadius,
	} {
		h = mixF(h, v)
	}

	return h
}

// mixBehind folds a group painted behind a pane, and whether that pane can
// still keep its backdrop. A mask has no signature. When the group has a pane of
// its own, the signature of that one stands for what its filter shows.
func (s *paneScan) mixBehind(h uint64, node *groupNode, area image.Rectangle) (uint64, bool) {
	if hasMaskedGroup(node) {
		return h, false
	}

	h = s.mixGroup(h, node, area, !clipsExactly(node))

	for i := range s.renderer.retained.current {
		pane := &s.renderer.retained.current[i]
		if pane.node == node && pane.box.Overlaps(area) {
			return mix64(h, pane.sig), pane.keep
		}
	}

	return h, true
}

func hasMaskedGroup(node *groupNode) bool {
	if node.group != nil && node.group.Mask != nil {
		return true
	}

	return slices.ContainsFunc(node.items, func(item paintItem) bool {
		return item.child != nil && hasMaskedGroup(item.child)
	})
}

// mixGroup folds the operations of a group that reach area, or all of them.
func (s *paneScan) mixGroup(h uint64, node *groupNode, area image.Rectangle, all bool) uint64 {
	before := h

	for i := range node.items {
		if child := node.items[i].child; child != nil {
			h = s.mixGroup(h, child, area, all)
		} else {
			h = s.mixOp(h, node.items[i].op, area, all)
		}
	}

	if node.group != nil && (h != before || all) {
		h = mixStr(mixStr(mixStr(h, node.group.Mode), node.group.Filter), node.group.BackdropFilter)
		h = mixPaneStyle(mixRect(h, node.backdropBox), node)
	}

	return h
}

// mixOp folds one operation that reaches area, or any operation when all is set.
func (s *paneScan) mixOp(h uint64, op *layout.DisplayOp, area image.Rectangle, all bool) uint64 {
	if !all && !s.touches(op, area) {
		return h
	}

	dx, dy := s.offset(op)
	h = mixF(mixF(h, dx), dy)
	h = mixF(h, s.renderer.autospace[op])

	return sigOpExtra(sigOp(h, op), op)
}

// sigOpExtra folds the rare fields that shape pixels and that sigOp leaves out.
func sigOpExtra(h uint64, op *layout.DisplayOp) uint64 {
	if !op.HasBoundExtra() {
		return mix64(h, 0)
	}

	h = mix64(h, bit(op.UprightText())|bit(op.HasProjective)<<1|bit(op.HasPath)<<2|
		bit(op.HasGlyphBasis)<<3|bit(op.HasClip)<<4|bit(op.Path.Closed)<<5)
	h = mix64(mix64(h, uint64(op.ImgW)), uint64(op.ImgH)) //nolint:gosec // reason: image sizes are not negative.
	h = mixStr(h, op.ImageRendering())
	h = mixF(h, op.TextWordSpacing())

	m := &op.Projective
	for _, v := range [9]float64{m.A, m.B, m.C, m.D, m.E, m.F, m.G, m.H, m.I} {
		h = mixF(h, v)
	}

	for _, v := range [8]float64{
		op.GlyphBasis.A, op.GlyphBasis.B, op.GlyphBasis.C, op.GlyphBasis.D,
		op.ClipX, op.ClipY, op.ClipW, op.ClipH,
	} {
		h = mixF(h, v)
	}

	for _, p := range op.Path.Points {
		h = mixF(mixF(h, p.X), p.Y)
	}

	return h
}

func mixRect(h uint64, r image.Rectangle) uint64 {
	for _, v := range [4]int{r.Min.X, r.Min.Y, r.Max.X, r.Max.Y} {
		h = mix64(h, uint64(v)) //nolint:gosec // reason: the bit pattern is what the hash needs.
	}

	return h
}

// backdropSample is the part of a surface the filter of node reads to fill box.
func backdropSample(node *groupNode, box, bounds image.Rectangle) image.Rectangle {
	if box.Empty() {
		return image.Rectangle{}
	}

	radius := backdropBlurShaderRadius(node.backdrop.BlurPx)
	pad := int(math.Ceil(radius+node.backdrop.RefractionPx)) + 1

	return box.Inset(-pad).Intersect(bounds)
}

// drawRetained paints the filtered backdrop of node from its kept texture and
// fills that texture first when it is stale. It reports false when the caller
// has to filter without it.
func (renderer *Renderer) drawRetained(dst *ebiten.Image, node *groupNode, filterBox image.Rectangle) bool {
	retained := &renderer.retained
	if retained.dst == nil || retained.dst != dst {
		return false
	}

	at := slices.IndexFunc(retained.current, func(p currentPane) bool { return p.node == node })
	if at < 0 || !retained.current[at].keep || retained.current[at].box.Empty() {
		return false
	}

	want, pane := &retained.current[at], &retained.panes[at]
	if pane.valid && pane.sig == want.sig {
		retained.stats.Reuses++
	} else {
		img := retained.surface(at, filterBox, dst.Bounds().Size())
		pane.valid = false

		if img == nil || !renderer.filterBackdrop(dst, node, filterBox, want.box, img) {
			return false
		}

		pane.sig, pane.box, pane.valid = want.sig, want.box, true
	}

	region := image.Rectangle{Max: pane.box.Size()}

	surface, ok := pane.img.SubImage(region).(*ebiten.Image)
	if !ok {
		return false
	}

	opts := &ebiten.DrawImageOptions{Blend: ebiten.BlendCopy}
	opts.GeoM.Translate(float64(pane.box.Min.X), float64(pane.box.Min.Y))
	dst.DrawImage(surface, opts)

	return true
}
