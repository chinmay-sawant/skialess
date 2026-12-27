package replay

import (
	"fmt"
	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/hajimehoshi/ebiten/v2"
	"image"
	"testing"
)

// tallDocumentDisplay builds a synthetic ~6,000-op, 20,000px-tall page
// resembling a long article (e.g., Wikipedia): card boxes with folded chunk
// runs (fill rects, stroke rects, lines), blend/isolation groups, clipped ops,
// unbounded rotated ops, pinned z-index overlays, and viewport-fixed chrome.
func tallDocumentDisplay(targetOps int) *layout.Display {
	const (
		pageW = 1280
		pageH = 20000
		rowH  = 80
	)

	d := &layout.Display{
		Width:          pageW,
		Height:         pageH,
		PointsPerPixel: 1,
	}

	addOp := func(op layout.DisplayOp) {
		idx := len(d.Ops)
		d.Ops = append(d.Ops, op)
		d.Order = append(d.Order, idx)
	}

	// Page background (huge rect -> lands in globals).
	addOp(layout.DisplayOp{
		Kind: layout.DisplayOpFillRect,
		X:    0, Y: 0, W: pageW, H: pageH,
		R: 1, G: 1, B: 1, Alpha: 1,
	})

	// Populate vertical bands of 4 cards per row, each card owning a box with
	// multiple ops so buildChunks folds them into chunkRuns.
	rows := pageH / rowH
	opsPerCard := 6
	cardsPerRow := 4
	if targetOps > 0 {
		neededCards := (targetOps + opsPerCard - 1) / opsPerCard
		if r := (neededCards + cardsPerRow - 1) / cardsPerRow; r > rows {
			rows = r
			d.Height = rows * rowH
		}
	}

	groupID := 1
	for row := 0; row < rows && len(d.Ops) < targetOps-20; row++ {
		y := float64(row * rowH)
		for col := 0; col < cardsPerRow && len(d.Ops) < targetOps-20; col++ {
			x := float64(16 + col*312)
			w := 296.0
			h := 68.0
			d.Boxes = append(d.Boxes, layout.Box{
				ID: fmt.Sprintf("c-%d-%d", row, col),
				X:  x, Y: y + 6, W: w, H: h,
			})

			// Card background + border + inner accents (folded into a chunkRun).
			addOp(layout.DisplayOp{
				Kind: layout.DisplayOpFillRect,
				X:    x, Y: y + 6, W: w, H: h,
				R: 0.96, G: 0.96, B: 0.98, Alpha: 1,
			})
			addOp(layout.DisplayOp{
				Kind: layout.DisplayOpStrokeRect,
				X:    x, Y: y + 6, W: w, H: h,
				Width: 1, R: 0.8, G: 0.8, B: 0.85, Alpha: 1,
			})
			addOp(layout.DisplayOp{
				Kind: layout.DisplayOpFillRect,
				X:    x + 8, Y: y + 14, W: 120, H: 14,
				R: 0.2, G: 0.2, B: 0.25, Alpha: 1,
			})
			addOp(layout.DisplayOp{
				Kind: layout.DisplayOpFillRect,
				X:    x + 8, Y: y + 34, W: 240, H: 10,
				R: 0.35, G: 0.35, B: 0.4, Alpha: 1,
			})
			addOp(layout.DisplayOp{
				Kind: layout.DisplayOpLine,
				X:    x + 8, Y: y + 52, W: 260, H: 0,
				Width: 1, R: 0.7, G: 0.7, B: 0.75, Alpha: 1,
			})

			// Periodically add a clipped op or a non-normal blend group.
			if col == 3 && row%10 == 0 {
				g := &layout.DisplayGroup{ID: groupID, Mode: "multiply", Isolate: true}
				groupID++
				op := layout.DisplayOp{
					Kind: layout.DisplayOpFillRect,
					X:    x + 200, Y: y + 14, W: 60, H: 40,
					R: 0.9, G: 0.85, B: 0.7, Alpha: 1,
				}
				op.SetBlendGroup(g)
				addOp(op)
			} else {
				op := layout.DisplayOp{
					Kind: layout.DisplayOpFillRect,
					X:    x + 8, Y: y + 56, W: 180, H: 10,
					R: 0.45, G: 0.45, B: 0.5, Alpha: 1,
				}
				if col == 0 && row%5 == 0 {
					op.SetOverflowClip(x, y+6, w, h)
				}
				addOp(op)
			}
		}
	}

	// Unbounded rotated op (must always be visited via globals).
	addOp(layout.DisplayOp{
		Kind: layout.DisplayOpFillRect,
		X:    100, Y: 5000, W: 40, H: 40,
		RotateDeg: 30,
		R:         0.2, G: 0.6, B: 0.9, Alpha: 1,
	})

	// Pinned z-index overlay at y=100 (pinZ=100).
	addOp(layout.DisplayOp{
		Kind: layout.DisplayOpFillRect,
		X:    20, Y: 100, W: 240, H: 48,
		ZIndex: 100, ZIndexSet: true,
		R: 0.1, G: 0.4, B: 0.8, Alpha: 1,
	})

	// Direct viewport-fixed header chrome at y=0..48.
	addOp(layout.DisplayOp{
		Kind: layout.DisplayOpFillRect,
		X:    0, Y: 0, W: pageW, H: 48,
		Fixed: true,
		R:     0.1, G: 0.1, B: 0.15, Alpha: 1,
	})

	// Non-normal blend group containing a viewport-fixed badge at y=8..36.
	fixedGroup := &layout.DisplayGroup{ID: groupID, Mode: "multiply", Isolate: true}
	fixedGroupOp := layout.DisplayOp{
		Kind: layout.DisplayOpFillRect,
		X:    1180, Y: 8, W: 80, H: 28,
		Fixed: true,
		R:     0.8, G: 0.2, B: 0.2, Alpha: 1,
	}
	fixedGroupOp.SetBlendGroup(fixedGroup)
	addOp(fixedGroupOp)

	return d
}

// TestTiledPaintChunkedMatchesLinearScan verifies that spatial tile culling in
// paintChunkedRects selects the exact same ops in the exact same paint order as
// a full linear scan across scrolled viewports, fixed ops, fixed groups, pinned
// z-index layers, clips, blend groups, and unbounded ops.
func TestTiledPaintChunkedMatchesLinearScan(t *testing.T) {
	d := tallDocumentDisplay(6000)

	type recordedOp struct {
		op     *layout.DisplayOp
		dx, dy float64
	}

	collectLinear := func(p *chunkPlan, pick opPicker) []recordedOp {
		var out []recordedOp
		var walkGroup func(n *groupNode)
		walkGroup = func(n *groupNode) {
			for i := range n.items {
				it := &n.items[i]
				if it.child != nil {
					walkGroup(it.child)
					continue
				}
				if dx, dy, ok := pick(it.op); ok {
					out = append(out, recordedOp{op: it.op, dx: dx, dy: dy})
				}
			}
		}
		for i := range p.items {
			it := &p.items[i]
			switch {
			case it.group != nil:
				walkGroup(it.group)
			case it.run != nil:
				for _, op := range it.run.ops {
					if dx, dy, ok := pick(op); ok {
						out = append(out, recordedOp{op: op, dx: dx, dy: dy})
					}
				}
			case it.op != nil:
				if dx, dy, ok := pick(it.op); ok {
					out = append(out, recordedOp{op: it.op, dx: dx, dy: dy})
				}
			}
		}
		return out
	}

	collectTiled := func(r *Renderer, p *chunkPlan, rects []image.Rectangle, includeFixed bool, pick opPicker) []recordedOp {
		var out []recordedOp
		var walkGroup func(n *groupNode)
		walkGroup = func(n *groupNode) {
			for i := range n.items {
				it := &n.items[i]
				if it.child != nil {
					walkGroup(it.child)
					continue
				}
				if dx, dy, ok := pick(it.op); ok {
					out = append(out, recordedOp{op: it.op, dx: dx, dy: dy})
				}
			}
		}
		cands := r.gatherPlanCandidates(p, rects, includeFixed)
		for _, at := range cands {
			it := &p.items[at]
			switch {
			case it.group != nil:
				walkGroup(it.group)
			case it.run != nil:
				for _, op := range it.run.ops {
					if dx, dy, ok := pick(op); ok {
						out = append(out, recordedOp{op: op, dx: dx, dy: dy})
					}
				}
			case it.op != nil:
				if dx, dy, ok := pick(it.op); ok {
					out = append(out, recordedOp{op: it.op, dx: dx, dy: dy})
				}
			}
		}
		return out
	}

	var r Renderer
	defer r.Close()

	p := r.chunkPlanFor(d)
	if p == nil || p.tiles == nil {
		t.Fatal("expected chunk plan with tile index")
	}

	viewport := image.Rect(0, 0, 1280, 800)
	ppt := d.PointsPerPixel

	cases := []struct {
		name         string
		dx, dy       float64
		pinZ         int
		pinDx, pinDy float64
		includeFixed bool
		unfixedOnly  bool
		pinnedOnly   bool
	}{
		{name: "top_with_fixed_and_pinned", dx: 0, dy: 0, pinZ: 100, pinDx: 0, pinDy: 0, includeFixed: true},
		{name: "mid_scroll_8000_with_fixed_and_pinned", dx: 0, dy: -8000, pinZ: 100, pinDx: 0, pinDy: 0, includeFixed: true},
		{name: "bottom_scroll_19000_with_fixed", dx: 0, dy: -19000, pinZ: 0, includeFixed: true},
		{name: "unfixed_z_scroll_5000", dx: 0, dy: -5000, pinZ: 100, includeFixed: false, unfixedOnly: true},
		{name: "pinned_z_at_top", dx: 0, dy: 0, pinZ: 100, includeFixed: false, pinnedOnly: true},
		{name: "overscan_strip_128px", dx: 0, dy: -12000, pinZ: 0, includeFixed: false, unfixedOnly: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bounds := viewport
			if tc.name == "overscan_strip_128px" {
				bounds = image.Rect(0, 0, 1280, 128)
			}
			rect := visibleRect(bounds, tc.dx, tc.dy)
			pinRect := visibleRect(bounds, tc.pinDx, tc.pinDy)

			var queryRects []image.Rectangle
			var pick opPicker

			switch {
			case tc.unfixedOnly:
				queryRects = []image.Rectangle{rect}
				pick = func(op *layout.DisplayOp) (float64, float64, bool) {
					if op.Fixed || atPinZ(op, tc.pinZ) || !opTouches(op, ppt, rect) {
						return 0, 0, false
					}
					return tc.dx, tc.dy, true
				}
			case tc.pinnedOnly:
				queryRects = []image.Rectangle{rect}
				pick = func(op *layout.DisplayOp) (float64, float64, bool) {
					if op.Fixed || !atPinZ(op, tc.pinZ) || !opTouches(op, ppt, rect) {
						return 0, 0, false
					}
					return tc.dx, tc.dy, true
				}
			default:
				queryRects = []image.Rectangle{rect}
				if tc.pinZ > 0 && pinRect != rect {
					queryRects = append(queryRects, pinRect)
				}
				pick = func(op *layout.DisplayOp) (float64, float64, bool) {
					odx, ody, q := tc.dx, tc.dy, rect
					if tc.pinZ > 0 && op.ZIndexSet && int(op.ZIndex) >= tc.pinZ {
						odx, ody, q = tc.pinDx, tc.pinDy, pinRect
					}
					if op.Fixed {
						q = bounds
						odx, ody = 0, 0
					}
					if !opTouches(op, ppt, q) {
						return 0, 0, false
					}
					return odx, ody, true
				}
			}

			want := collectLinear(p, pick)
			got := collectTiled(&r, p, queryRects, tc.includeFixed, pick)

			if len(got) != len(want) {
				t.Fatalf("picked op count = %d, want %d", len(got), len(want))
			}
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("op[%d] = %+v, want %+v", i, got[i], want[i])
				}
			}

			// Verify spatial culling actually reduced the candidate set dramatically.
			cands := r.gatherPlanCandidates(p, queryRects, tc.includeFixed)
			if len(cands) >= len(p.items)/4 {
				t.Fatalf("expected spatial culling to inspect <25%% of items, got %d of %d", len(cands), len(p.items))
			}
		})
	}
}

// TestPaintRunUsesCachedChunkSig verifies that paintRun / chunkRaster reuses
// the precomputed cachedChunkSig when no op fields changed, and invalidates
// when an op mutates in place.
func TestPaintRunUsesCachedChunkSig(t *testing.T) {
	d := cardBenchDisplay()
	var r Renderer
	defer r.Close()

	p := r.chunkPlanFor(d)
	if p == nil {
		t.Fatal("chunkPlanFor returned nil")
	}

	run := firstRun(p)
	if run == nil {
		t.Fatal("expected at least one chunk run")
	}
	if !run.hasSig {
		t.Fatal("expected sealed signature on chunk run")
	}

	e1 := r.chunkRaster(d, p, run)
	if e1 == nil {
		t.Fatal("chunkRaster returned nil")
	}
	genBefore := run.writeGen

	// Second call without mutations must reuse the cached entry and writeGen.
	e2 := r.chunkRaster(d, p, run)
	if e2 != e1 {
		t.Fatal("unchanged chunkRaster did not hit cache")
	}
	if run.writeGen != genBefore {
		t.Fatal("unchanged chunkRaster unexpectedly changed writeGen")
	}

	// Mutate an op color in place; chunkRaster must detect the writeGen miss
	// and refresh the signature.
	run.ops[0].R = 0.123
	e3 := r.chunkRaster(d, p, run)
	if e3 == nil {
		t.Fatal("mutated chunkRaster returned nil")
	}
	if e3.sig == e1.sig {
		t.Fatal("mutated chunkRaster kept stale signature")
	}
	if run.writeGen == genBefore {
		t.Fatal("mutated chunkRaster did not refresh writeGen")
	}
}

// TestTiledPaintChunkedDrawCountsMatchLinear verifies end-to-end that
// DrawVisiblePinned, DrawVisibleUnfixedZ, DrawPinnedZ, and DrawRectUnfixedZ
// execute the exact same op and chunk-blit counts with spatial tile culling
// enabled vs full linear scan.
func TestTiledPaintChunkedDrawCountsMatchLinear(t *testing.T) {
	d := tallDocumentDisplay(6000)
	dst := ebiten.NewImage(1280, 800)
	defer dst.Deallocate()

	var r Renderer
	defer r.Close()

	// Warm plan and chunk cache so bake counts don't differ between runs.
	r.DrawVisiblePinned(dst, d, 0, -8000, 100, 0, 0)
	r.DrawVisibleUnfixedZ(dst, d, 0, -8000, 100)
	r.DrawPinnedZ(dst, d, 100, 0, 0)
	r.DrawRectUnfixedZ(dst, d, image.Rect(0, 100, 1280, 400), 100)

	p := r.chunkPlanFor(d)
	if p == nil || p.tiles == nil {
		t.Fatal("missing tile index")
	}

	measure := func(fn func()) (int64, int64) {
		replayCounts.on.Store(true)
		defer replayCounts.on.Store(false)
		replayCounts.ops.Store(0)
		replayCounts.blits.Store(0)
		fn()
		return replayCounts.ops.Load(), replayCounts.blits.Load()
	}

	checks := []struct {
		name string
		fn   func()
	}{
		{"DrawVisiblePinned", func() { r.DrawVisiblePinned(dst, d, 0, -8000, 100, 0, 0) }},
		{"DrawVisibleUnfixedZ", func() { r.DrawVisibleUnfixedZ(dst, d, 0, -8000, 100) }},
		{"DrawPinnedZ", func() { r.DrawPinnedZ(dst, d, 100, 0, 0) }},
		{"DrawRectUnfixedZ", func() { r.DrawRectUnfixedZ(dst, d, image.Rect(0, 100, 1280, 400), 100) }},
	}

	for _, c := range checks {
		t.Run(c.name, func(t *testing.T) {
			tiledOps, tiledBlits := measure(c.fn)

			saved := p.tiles
			p.tiles = nil
			linearOps, linearBlits := measure(c.fn)
			p.tiles = saved

			if tiledOps != linearOps || tiledBlits != linearBlits {
				t.Fatalf("tiled (ops=%d blits=%d) != linear (ops=%d blits=%d)",
					tiledOps, tiledBlits, linearOps, linearBlits)
			}
		})
	}
}

// BenchmarkTallDocumentScroll6000Ops benchmarks DrawVisiblePinned and
// DrawVisibleUnfixedZ while scrolling a 6,000-op, 20,000px-tall document on a
// 1280x800 viewport.
func BenchmarkTallDocumentScroll6000Ops(b *testing.B) {
	d := tallDocumentDisplay(6000)
	dst := ebiten.NewImage(1280, 800)
	defer dst.Deallocate()

	var r Renderer
	defer r.Close()

	// Warm plan, tile index, and chunk cache.
	r.DrawVisiblePinned(dst, d, 0, 0, 100, 0, 0)
	r.DrawVisibleUnfixedZ(dst, d, 0, 0, 100)

	p := r.chunkPlanFor(d)
	b.Logf("ops=%d planItems=%d height=%d", len(d.Ops), len(p.items), d.Height)

	b.Run("DrawVisiblePinned/tiled", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			dy := -float64((i * 120) % 18000)
			r.DrawVisiblePinned(dst, d, 0, dy, 100, 0, 0)
		}
	})

	b.Run("DrawVisiblePinned/linear_baseline", func(b *testing.B) {
		savedTiles := p.tiles
		p.tiles = nil
		defer func() { p.tiles = savedTiles }()

		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			dy := -float64((i * 120) % 18000)
			r.DrawVisiblePinned(dst, d, 0, dy, 100, 0, 0)
		}
	})

	b.Run("DrawVisibleUnfixedZ/tiled", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			dy := -float64((i * 120) % 18000)
			r.DrawVisibleUnfixedZ(dst, d, 0, dy, 100)
		}
	})

	b.Run("DrawVisibleUnfixedZ/linear_baseline", func(b *testing.B) {
		savedTiles := p.tiles
		p.tiles = nil
		defer func() { p.tiles = savedTiles }()

		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			dy := -float64((i * 120) % 18000)
			r.DrawVisibleUnfixedZ(dst, d, 0, dy, 100)
		}
	})

	strip := ebiten.NewImage(1280, 128)
	defer strip.Deallocate()
	b.Run("DrawVisibleUnfixedZ/overscan_128px_tiled", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			dy := -float64((i * 120) % 18000)
			r.DrawVisibleUnfixedZ(strip, d, 0, dy, 100)
		}
	})
}
