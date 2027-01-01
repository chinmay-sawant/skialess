package replay

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
	"github.com/chinmay-sawant/skialess/replayable"
	"github.com/hajimehoshi/ebiten/v2"
)

type testState struct {
	Focus       string
	Hover       string
	Active      string
	Theme       *css.Sheet
	Images      func(src string) ([]byte, error)
	RetainState bool
	CullWindow  *layout.CullWindow
}

func testDisplayList(ctx context.Context, source string, width, height int) (*layout.Display, error) {
	return testDisplayListState(ctx, source, width, height, testState{})
}

func testDisplayListState(ctx context.Context, source string, width, height int, state testState) (*layout.Display, error) {
	if ctx == nil {
		return nil, errors.New("nil context")
	}
	doc, err := html.Parse([]byte(source))
	if err != nil {
		return nil, fmt.Errorf("test parse: %w", err)
	}
	var extra []*css.Sheet
	if state.Theme != nil {
		extra = []*css.Sheet{state.Theme}
	}
	styled, err := css.Apply(ctx, doc, css.Options{
		WidthPx:  width,
		HeightPx: height,
		Media:    "screen",
		Extra:    extra,
		Focus:    state.Focus,
		Hover:    state.Hover,
		Active:   state.Active,
	})
	if err != nil {
		return nil, fmt.Errorf("test css: %w", err)
	}
	display, err := layout.DisplayListOptions(ctx, styled, layout.Options{
		Images:      state.Images,
		RetainState: state.RetainState,
		CullWindow:  state.CullWindow,
	})
	if err != nil {
		return nil, fmt.Errorf("test display: %w", err)
	}
	return display, nil
}

func testReplayable(d *layout.Display) bool {
	return replayable.Replayable(d)
}

func TestAllKageShadersCompile(t *testing.T) {
	t.Parallel()
	shaders := []struct {
		name string
		src  []byte
	}{
		{"sdf_rect.kage", sdfRectKageSrc},
		{"sdf_rect_corners.kage", sdfCornersKageSrc},
		{"group_blend.kage", []byte(groupBlendSource)},
		{"backdrop_blur.kage", []byte(backdropBlurSource)},
		{"backdrop_scale.kage", []byte(backdropScaleSource)},
	}
	for _, s := range shaders {
		if len(s.src) == 0 {
			t.Errorf("%s: embedded source is empty", s.name)
			continue
		}
		if _, err := ebiten.NewShader(s.src); err != nil {
			t.Errorf("%s: compile failed: %v", s.name, err)
		}
	}
}
