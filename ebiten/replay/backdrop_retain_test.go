package replay

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/hajimehoshi/ebiten/v2"
)

// TestPaneSignatureCoversEveryField changes each field of an operation in turn.
// A new blinkless field fails here until the signature folds it or the list
// below says why it does not shape the operation's own pixels.
func TestPaneSignatureCoversEveryField(t *testing.T) {
	t.Parallel()

	ignored := strings.Fields(`ID URI Alt StickyID PositionedSeq Positioned Pinned IsBackground
		FootnoteCall FootnoteRise imgDigest imgDigestLen imgDigestSet TextShadow IsOutline
		BgFixed CanvasBackground CanvasLayer CanvasFill StackCtxID StackCtxParentID Pristine
		GroupMark BlendGroup opExtra XformSet IsJPEG TextAutospace`)

	sign := func(op *layout.DisplayOp) uint64 { return sigOpExtra(sigOp(fnvOffsetBasis, op), op) }
	base := func() *layout.DisplayOp {
		op := &layout.DisplayOp{
			Kind: layout.DisplayOpText, W: 10, H: 10, Alpha: 1, Size: 10, Text: "a", XformSet: true,
		}
		op.SetXform(layout.IdentityMatrix())

		return op
	}

	plain := sign(base())
	seen := 0

	check := func(name string, op *layout.DisplayOp, field reflect.Value) {
		if slices.Contains(ignored, name) {
			return
		}

		seen++

		mutatePaneField(t, name, op, field)

		if sign(op) == plain {
			t.Errorf("a change of %s keeps the signature", name)
		}
	}

	opType := reflect.TypeFor[layout.DisplayOp]()
	for i := range opType.NumField() {
		op := base()
		if opType.Field(i).Anonymous {
			extra := opType.Field(i).Type.Elem()
			for j := range extra.NumField() {
				inner := base()
				check(extra.Field(j).Name, inner, reflect.ValueOf(inner).Elem().Field(i).Elem().Field(j))
			}

			continue
		}

		check(opType.Field(i).Name, op, reflect.ValueOf(op).Elem().Field(i))
	}

	if seen < 50 {
		t.Fatalf("checked %d fields", seen)
	}
}

func mutatePaneField(t *testing.T, name string, op *layout.DisplayOp, field reflect.Value) {
	t.Helper()

	switch name {
	case "Image":
		op.Kind = layout.DisplayOpImage
		field.SetBytes([]byte{1, 2, 3})

		return
	case "TextStrokeAlpha", "TextStrokeColor":
		op.TextStrokeWidth = 1
	}

	switch field.Kind() {
	case reflect.Float64, reflect.Float32:
		field.SetFloat(0.25)
	case reflect.Int, reflect.Int32, reflect.Int64:
		field.SetInt(3)
	case reflect.Uint8, reflect.Uint64:
		field.SetUint(3)
	case reflect.Bool:
		field.SetBool(!field.Bool())
	case reflect.String:
		field.SetString("other")
	case reflect.Array:
		field.Index(field.Len() - 1).SetFloat(0.5)
	case reflect.Struct:
		if points := field.FieldByName("Points"); points.IsValid() {
			points.Set(reflect.ValueOf([]layout.DisplayPoint{{X: 1, Y: 2}}))

			return
		}

		field.Field(0).SetFloat(0.5)
	case reflect.Pointer:
		made := reflect.New(field.Type().Elem())
		if segs := made.Elem().FieldByName("Segs"); segs.IsValid() {
			segs.Set(reflect.MakeSlice(segs.Type(), 1, 1))
		}

		if img := made.Elem().FieldByName("Image"); img.IsValid() {
			img.SetBytes([]byte{1, 2, 3})
		}

		field.Set(made)
	default:
		t.Fatalf("%s: no change for a %v", name, field.Kind())
	}
}

const (
	paneViewW = 420
	paneViewH = 320
)

// paneModel is the state of the random page. Every field changes something
// inside a pane, behind one, or about the pane itself.
type paneModel struct {
	title, behind, under, loose string
	hot                         int
	shift                       int
	blur, blur2                 int
	dark, second, tall, mixed   bool
	smudge, nested, masked      bool
	dx, dy, width               int
}

func (m *paneModel) html() string {
	var out strings.Builder

	theme := "#3a1c71,#ffaf7b"
	if m.dark {
		theme = "#101418,#304050"
	}

	fmt.Fprintf(&out, `<html><head><style>body{margin:0;font-size:13px;color:#fff;background:#202040}
.page{height:900px;background:linear-gradient(135deg,%s);padding:16px}
.pane{backdrop-filter:blur(%dpx) saturate(1.3);background:rgba(255,255,255,.18);border:1px solid rgba(255,255,255,.35);border-radius:14px;padding:12px;margin-bottom:14px}
.b{backdrop-filter:blur(%dpx)}.card{display:inline-block;width:80px;padding:8px;margin:4px;border-radius:8px;background:rgba(20,20,50,.45);box-shadow:0 6px 14px rgba(0,0,0,.35)}
.hot{background:rgba(90,90,170,.6)}.abs{position:absolute;width:60px;height:60px;background:#e04060;color:#fff}
</style></head><body><div class="page">`, theme, m.blur, m.blur2)
	fmt.Fprintf(&out, `<div class="abs" style="left:%dpx;top:40px">%s</div>`, 30+m.shift, m.behind)

	// A whole blur radius puts taps on pixel edges, where filter: blur() rounds
	// by the size its scratch texture happens to have.
	if m.smudge {
		fmt.Fprintf(&out, `<div class="abs" style="left:%dpx;top:190px;filter:blur(3.1px)">smudge</div>`, 200-m.shift)
	}

	if m.mixed {
		out.WriteString(`<div class="abs" style="left:300px;top:60px;mix-blend-mode:multiply">mix</div>`)
	}

	if m.masked {
		out.WriteString(`<div class="abs" style="left:240px;top:60px;mask-image:linear-gradient(#000,transparent)">mask</div>`)
	}

	fmt.Fprintf(&out, `<div class="pane" style="position:relative"><b>%s</b><p>Frosted panel</p>`, m.title)

	if m.nested {
		out.WriteString(`<div class="pane b">inner</div>`)
	}

	fmt.Fprintf(&out, `</div><p>%s</p>`, m.under)

	if m.second {
		out.WriteString(`<div class="pane b" style="position:relative">`)
		for i := range 6 {
			class := "card"
			if i == m.hot {
				class += " hot"
			}

			fmt.Fprintf(&out, `<div class="%s">Entry %d</div>`, class, i)
		}

		if m.tall {
			out.WriteString(`<p>one more line</p>`)
		}

		out.WriteString(`</div>`)
	}

	fmt.Fprintf(&out, `<p style="position:relative">%s</p></div></body></html>`, m.loose)

	return out.String()
}

// change edits the model and names what it did.
func (m *paneModel) change(rng *rand.Rand, step int) string {
	word := fmt.Sprintf("v%d", step)

	switch rng.IntN(22) {
	case 0, 1, 2, 3:
		m.title = word

		return "text inside the first pane"
	case 4, 5, 6, 7:
		m.hot = rng.IntN(7)

		return "hover inside the second pane"
	case 8:
		m.behind = word

		return "text behind the first pane"
	case 9:
		m.shift = rng.IntN(120)

		return "move behind the panes"
	case 10:
		m.under = word

		return "text between the panes"
	case 11:
		m.loose = word

		return "text below the panes"
	case 12:
		m.blur = 2 + rng.IntN(20)

		return "blur of the first pane"
	case 13:
		m.blur2 = 2 + rng.IntN(20)

		return "blur of the second pane"
	case 14:
		m.dark = !m.dark

		return "theme"
	case 15:
		m.second = !m.second

		return "second pane"
	case 16:
		m.tall = !m.tall

		return "height of the second pane"
	case 17:
		m.smudge = !m.smudge

		return "blurred box behind"
	case 18:
		m.mixed = !m.mixed

		return "blended box behind"
	case 19:
		if rng.IntN(2) == 0 {
			m.nested = !m.nested

			return "nested pane"
		}

		m.masked = !m.masked

		return "masked box behind"
	case 20:
		m.dy = -rng.IntN(260)
		m.dx = -rng.IntN(2) * 11

		return "scroll"
	default:
		m.width = paneViewW - rng.IntN(2)*60

		return "resize"
	}
}

// paneDamage is the painted box of every operation that only one of the two
// displays has: what a page reports as dirty. The blur of a pane reaches
// further, which is for the renderer to notice.
func paneDamage(prev, next *layout.Display, dx, dy int) []image.Rectangle {
	type entry struct {
		count int
		box   image.Rectangle
	}

	entries := map[uint64]*entry{}
	add := func(d *layout.Display, by int) {
		for i := range d.Ops {
			op := &d.Ops[i]

			box, ok := opBounds(op, d.PointsPerPixel)
			if !ok {
				box = canvasRect(d)
			}

			sig := sigOpExtra(sigOp(fnvOffsetBasis, op), op)
			if op.GroupBoundary() != 0 {
				continue
			}

			if entries[sig] == nil {
				entries[sig] = &entry{box: box}
			}

			entries[sig].count += by
		}
	}

	add(prev, -1)
	add(next, 1)

	var out []image.Rectangle

	for _, e := range entries {
		if e.count != 0 && !e.box.Empty() {
			out = append(out, e.box.Add(image.Pt(dx, dy)))
		}
	}

	if len(out) == 0 {
		// A changed filter moves no operation.
		out = append(out, image.Rect(0, 0, 1, 1))
	}

	return out
}

// TestGPUBackdropFrameMatchesWholePaint runs random page changes through the
// kept backdrops and compares every frame, byte for byte, with the page painted
// whole by a renderer that keeps none.
func TestGPUBackdropFrameMatchesWholePaint(t *testing.T) {
	if os.Getenv("OWNFRAME_REPLAY_GPU_TEST") != "1" {
		t.Skip("requires an isolated graphics session")
	}

	check := func() {
		var partial, reuses int

		for seed := range uint64(6) {
			stats := runPaneSeries(t, seed, 120)
			partial += stats.Partial
			reuses += stats.Reuses

			if t.Failed() {
				return
			}
		}

		if partial < 100 || reuses < 100 {
			t.Errorf("only %d partial frames and %d reused backdrops", partial, reuses)
		}

		paneCounts(t)
	}

	if err := ebiten.RunGame(&zoomGame{check: check}); err != nil {
		t.Fatal(err)
	}
}

func runPaneSeries(t *testing.T, seed uint64, steps int) BackdropStats {
	t.Helper()

	rng := rand.New(rand.NewPCG(seed, 7)) //nolint:gosec // reason: a fixed seed repeats the same page.
	model := &paneModel{blur: 16, blur2: 9, second: true, hot: -1, width: paneViewW}
	kept, plain := &Renderer{}, &Renderer{}

	defer kept.Close()
	defer plain.Close()

	var (
		prev     *layout.Display
		got      *ebiten.Image
		last     paneModel
		previous string
	)

	for step := range steps {
		what := "first frame"
		if step > 0 {
			what = model.change(rng, step)
		}

		if prev != nil && rng.IntN(8) == 0 {
			// A tick recolors an operation of the shown display in place.
			*model = last
			display := prev
			op := &display.Ops[rng.IntN(len(display.Ops))]
			op.R = rng.Float64()
			box, _ := opBounds(op, display.PointsPerPixel)
			compareFrame(t, kept, plain, got, display, model, []image.Rectangle{box.Add(image.Pt(model.dx, model.dy))}, seed, step, "color in place")

			continue
		}

		display, err := testDisplayList(context.Background(), model.html(), model.width, paneViewH)
		if err != nil {
			t.Error(err)

			return kept.BackdropStats()
		}

		var damage []image.Rectangle

		if got == nil || got.Bounds().Dx() != model.width {
			if got != nil {
				got.Deallocate()
			}

			got = ebiten.NewImage(model.width, paneViewH)
		} else if last.dx == model.dx && last.dy == model.dy {
			damage = paneDamage(prev, display, model.dx, model.dy)
		}

		if !compareFrame(t, kept, plain, got, display, model, damage, seed, step, previous+", then "+what) {
			return kept.BackdropStats()
		}

		prev, last, previous = display, *model, what
	}

	if used := kept.BackdropStats().RetainedPx; used > 2*paneViewW*paneViewH {
		t.Errorf("two panes keep %d pixels", used)
	}

	stats := kept.BackdropStats()
	kept.ReleaseBackdrops()

	if kept.BackdropStats().RetainedPx != 0 {
		t.Error("released backdrops keep their textures")
	}

	return stats
}

func compareFrame(t *testing.T, kept, plain *Renderer, got *ebiten.Image, display *layout.Display,
	model *paneModel, damage []image.Rectangle, seed uint64, step int, what string,
) bool {
	t.Helper()

	background := color.RGBA{R: 32, G: 32, B: 64, A: 255}
	partly := kept.DrawBackdropFrame(got, BackdropFrame{
		Display: display, Background: background, Dx: float64(model.dx), Dy: float64(model.dy), Damage: damage,
	})

	want := ebiten.NewImage(got.Bounds().Dx(), got.Bounds().Dy())
	defer want.Deallocate()

	want.Fill(background)
	plain.DrawVisible(want, display, float64(model.dx), float64(model.dy))

	size := 4 * got.Bounds().Dx() * got.Bounds().Dy()
	gotPix, wantPix := make([]byte, size), make([]byte, size)
	got.ReadPixels(gotPix)
	want.ReadPixels(wantPix)

	if bytes.Equal(gotPix, wantPix) {
		return true
	}

	count, worst, where := 0, 0, image.Rectangle{}

	for i := range gotPix {
		if d := max(int(gotPix[i])-int(wantPix[i]), int(wantPix[i])-int(gotPix[i])); d != 0 {
			count++
			worst = max(worst, d)
			at := image.Pt(i/4%got.Bounds().Dx(), i/4/got.Bounds().Dx())
			where = where.Union(image.Rectangle{Min: at, Max: at.Add(image.Pt(1, 1))})
		}
	}

	t.Errorf("seed %d step %d: %d bytes differ by up to %d in %v\n%s, partly %t, page %+v, damage %v",
		seed, step, count, worst, where, what, partly, *model, damage)

	return false
}

// paneCounts pins what one label change costs once the backdrops are kept.
func paneCounts(t *testing.T) {
	t.Helper()

	model := &paneModel{blur: 16, blur2: 16, second: true, hot: -1, width: paneViewW, title: "a"}
	renderer := &Renderer{}

	defer renderer.Close()

	dst := ebiten.NewImage(paneViewW, paneViewH)
	defer dst.Deallocate()

	var prev *layout.Display

	for step, title := range []string{"a", "b", "c"} {
		model.title = title

		display, err := testDisplayList(context.Background(), model.html(), paneViewW, paneViewH)
		if err != nil {
			t.Error(err)

			return
		}

		frame := BackdropFrame{Display: display, Background: color.White}
		if prev != nil {
			frame.Damage = paneDamage(prev, display, 0, 0)
		}

		renderer.ResetBackdropStats()
		renderer.DrawBackdropFrame(dst, frame)
		prev = display

		stats := renderer.BackdropStats()
		t.Logf("frame %d: %+v", step, stats)

		if step > 0 && (stats.Filters != 0 || stats.Partial != 1 || stats.PaintPx > 4000) {
			t.Errorf("a new label cost %+v", stats)
		}
	}
}

// TestGPUScaledBackdropStaysInsideItsRegion scales part of a larger scratch
// texture. The pixels next to that part belong to an earlier blur.
func TestGPUScaledBackdropStaysInsideItsRegion(t *testing.T) {
	if os.Getenv("OWNFRAME_REPLAY_GPU_TEST") != "1" {
		t.Skip("requires an isolated graphics session")
	}

	check := func() {
		scratch := ebiten.NewImageWithOptions(image.Rect(0, 0, 90, 100), &ebiten.NewImageOptions{Unmanaged: true})
		scratch.Fill(color.RGBA{G: 200, A: 200})

		part, ok := scratch.SubImage(image.Rect(4, 3, 86, 54)).(*ebiten.Image)
		if !ok {
			t.Error("no part")

			return
		}

		part.Fill(color.RGBA{R: 100, A: 100})

		dst := ebiten.NewImage(328, 203)
		drawScaled(dst, part)

		pixels := make([]byte, 4*328*203)
		dst.ReadPixels(pixels)

		for i := 0; i < len(pixels); i += 4 {
			if got := [4]byte(pixels[i:]); got != [4]byte{100, 0, 0, 100} {
				t.Errorf("pixel %d is %v", i/4, got)

				return
			}
		}
	}

	if err := ebiten.RunGame(&zoomGame{check: check}); err != nil {
		t.Fatal(err)
	}
}
