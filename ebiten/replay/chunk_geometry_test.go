package replay

import (
	"github.com/chinmay-sawant/blinkless/layout"
	"testing"
)

func replacementList(n int) *layout.Display {
	d := &layout.Display{Width: 1920, Height: 1080, PointsPerPixel: 1}
	for i := range n {
		y := float64(i * 26)
		d.Boxes = append(d.Boxes, layout.Box{X: 0, Y: y, W: 1920, H: 26})
		d.Ops = append(d.Ops, layout.DisplayOp{Kind: layout.DisplayOpFillRect, X: 1, Y: y, W: 1910, H: 1})
		d.Order = append(d.Order, i)
	}
	return d
}

func TestReplacementListGrid(t *testing.T) {
	var r Renderer
	a, b := replacementList(100), replacementList(100)
	first := r.chunkPlanFor(a)
	r.EvictDisplay(a)
	b.Ops[0].Y = 600
	next := r.chunkPlanFor(b)
	if first.grid != next.grid {
		t.Error("rebuilt unchanged grid")
	}
	if next.items[0].op != &b.Ops[0] {
		t.Error("stale operation")
	}
	r.EvictDisplay(b)
	b.Boxes[5].Y++
	if r.chunkPlanFor(b).grid == next.grid {
		t.Error("missed box movement")
	}
	r.plans.releaseIdle()
	if r.chunkPlanFor(a).grid == first.grid {
		t.Error("retained grid while idle")
	}
}

func BenchmarkReplacementList(b *testing.B) {
	var r Renderer
	d := replacementList(1000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.EvictDisplay(d)
		d.Ops[0].Y = float64(i % 2)
		r.chunkPlanFor(d)
	}
}
