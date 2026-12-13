package masking

import "testing"

func TestBoxRectForToken(t *testing.T) {
	t.Parallel()

	border := RectF{X: 10, Y: 20, W: 144, H: 96}
	chrome := BoxChrome{
		BorderL: 12, BorderR: 12, BorderT: 12, BorderB: 12,
		PadL: 12, PadR: 12, PadT: 12, PadB: 12,
	}

	cases := []struct {
		token string
		want  RectF
	}{
		{"border-box", border},
		{"padding-box", RectF{X: 22, Y: 32, W: 120, H: 72}},
		{"content-box", RectF{X: 34, Y: 44, W: 96, H: 48}},
		{"no-clip", border},
		{"fill-box", border},
		{"", border},
		{"bogus-box", border},
	}

	for _, tc := range cases {
		if got := BoxRectForToken(border, chrome, tc.token); got != tc.want {
			t.Errorf("BoxRectForToken(%q) = %v, want %v", tc.token, got, tc.want)
		}
	}
}

func TestParseRepeatShorthand(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in    string
		wantX string
		wantY string
	}{
		{"", "repeat", "repeat"},
		{"repeat", "repeat", "repeat"},
		{"no-repeat", "no-repeat", "no-repeat"},
		{"repeat-x", "repeat", "no-repeat"},
		{"repeat-y", "no-repeat", "repeat"},
		{"space round", "space", "round"},
		{"no-repeat space", "no-repeat", "space"},
	}

	for _, tc := range cases {
		gotX, gotY := ParseRepeatShorthand(tc.in)
		if gotX != tc.wantX || gotY != tc.wantY {
			t.Errorf("ParseRepeatShorthand(%q) = (%q, %q), want (%q, %q)",
				tc.in, gotX, gotY, tc.wantX, tc.wantY)
		}
	}
}

func TestResolveTileAxisAndTileLocal(t *testing.T) {
	t.Parallel()

	rep := ResolveTileAxis("repeat", 10, 10, 96, 10, 96, 48)
	if rep != (TileAxis{First: 10, Step: 48, Size: 48, Count: 2}) {
		t.Fatalf("repeat axis = %+v", rep)
	}

	space := ResolveTileAxis("space", 0, 0, 108, 0, 108, 48)
	if space != (TileAxis{First: 0, Step: 60, Size: 48, Count: 2}) {
		t.Fatalf("space axis = %+v", space)
	}

	round := ResolveTileAxis("round", 0, 0, 100, 0, 100, 48)
	if round != (TileAxis{First: 0, Step: 50, Size: 50, Count: 2}) {
		t.Fatalf("round axis = %+v", round)
	}

	noRep := ResolveTileAxis("no-repeat", 12, 0, 100, 0, 100, 48)
	if noRep != (TileAxis{First: 12, Step: 48, Size: 48, Count: 1}) {
		t.Fatalf("no-repeat axis = %+v", noRep)
	}

	localCases := []struct {
		pt   float64
		axis TileAxis
		want float64
		ok   bool
	}{
		{10, rep, 0, true},
		{57, rep, 47, true},
		{58, rep, 0, true},
		{105, rep, 47, true},
		{106, rep, 0, false},
		{9, rep, 0, false},
		{55, space, 0, false},
		{61, space, 1, true},
	}

	for _, tc := range localCases {
		got, ok := TileLocal(tc.pt, tc.axis)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("TileLocal(%.0f) = (%.1f, %v), want (%.1f, %v)",
				tc.pt, got, ok, tc.want, tc.ok)
		}
	}
}

func TestGradientTileSize(t *testing.T) {
	t.Parallel()

	cases := []struct {
		size  string
		wantW float64
		wantH float64
	}{
		{"auto", 96, 48},
		{"cover", 96, 48},
		{"contain", 96, 48},
		{"", 96, 48},
		{"48px", 48, 48},
		{"48px 24px", 48, 24},
		{"50% 50%", 48, 24},
		{"auto 24px", 96, 24},
		{"24px auto", 24, 48},
	}

	for _, tc := range cases {
		gotW, gotH := GradientTileSize(tc.size, 96, 48, nil)
		if gotW != tc.wantW || gotH != tc.wantH {
			t.Errorf("GradientTileSize(%q) = (%.1f, %.1f), want (%.1f, %.1f)",
				tc.size, gotW, gotH, tc.wantW, tc.wantH)
		}
	}
}

func TestPositionAnchor(t *testing.T) {
	t.Parallel()

	origin := RectF{X: 5, Y: 7, W: 96, H: 48}
	cases := []struct {
		pos   string
		wantX float64
		wantY float64
	}{
		{"0% 0%", 5, 7},
		{"48px 0", 53, 7},
		{"100% 100%", 53, 7},
		{"right bottom", 53, 7},
		{"center", 29, 7},
		{"left 10px top 5px", 15, 12},
		{"bogus", 5, 7},
	}

	for _, tc := range cases {
		gotX, gotY := PositionAnchor(tc.pos, origin, 48, 48, nil)
		if gotX != tc.wantX || gotY != tc.wantY {
			t.Errorf("PositionAnchor(%q) = (%.1f, %.1f), want (%.1f, %.1f)",
				tc.pos, gotX, gotY, tc.wantX, tc.wantY)
		}
	}
}

func TestCanvasPixels(t *testing.T) {
	t.Parallel()

	if got := CanvasPixels(0, 512); got != 1 {
		t.Errorf("CanvasPixels(0, 512) = %d, want 1", got)
	}
	if got := CanvasPixels(95.2, 512); got != 96 {
		t.Errorf("CanvasPixels(95.2, 512) = %d, want 96", got)
	}
	if got := CanvasPixels(1000, 512); got != 512 {
		t.Errorf("CanvasPixels(1000, 512) = %d, want 512", got)
	}
}
