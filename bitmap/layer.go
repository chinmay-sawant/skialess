package bitmap

import (
	"context"
	"image"
	"strconv"
	"strings"

	"github.com/chinmay-sawant/blinkless/layout"
)

// Layer paints d on a transparent canvas that covers rect, given in d's canvas
// pixels, at zoom times their resolution. A vector host uses it for content
// only pixels can express.
func Layer(d *layout.Display, rect image.Rectangle, zoom float64) (image.Image, error) {
	if d == nil || rect.Empty() || zoom <= 0 {
		return nil, nil
	}

	view := translateDisplay(d,
		int(float64(rect.Dx())*zoom), int(float64(rect.Dy())*zoom),
		-float64(rect.Min.X)*zoom, -float64(rect.Min.Y)*zoom, zoom, true)

	// Filter lengths are canvas pixels, so they grow with the resolution. The
	// groups are shared with d, so they are put back afterwards.
	seen := map[*layout.DisplayGroup]string{}
	defer func() {
		for group, filter := range seen {
			group.Filter = filter
		}
	}()

	for i := range view.Ops {
		for group := view.Ops[i].Group(); group != nil; group = group.Parent {
			if _, done := seen[group]; !done {
				seen[group] = group.Filter
				group.Filter = scaleFilter(group.Filter, zoom)
			}
		}
	}

	return PaintWithOptions(context.Background(), view, PaintOptions{Transparent: true})
}

// scaleFilter multiplies the lengths of blur() and drop-shadow() by zoom.
func scaleFilter(value string, zoom float64) string {
	if _, spatial, ok := FilterInfo(value); !ok || !spatial {
		return value
	}

	scale := func(token string) string {
		if length, ok := filterLength(token); ok && token != "" {
			return strconv.FormatFloat(length*zoom, 'f', -1, 64) + "px"
		}

		return token
	}

	calls := splitTopLevel(value, ' ')
	for i, call := range calls {
		name, args, _ := strings.Cut(call, "(")
		if lower := strings.ToLower(name); lower != "blur" && lower != "drop-shadow" {
			continue
		}

		tokens := splitTopLevel(strings.TrimSuffix(args, ")"), ' ')
		for j := range tokens {
			tokens[j] = scale(tokens[j])
		}

		calls[i] = name + "(" + strings.Join(tokens, " ") + ")"
	}

	return strings.Join(calls, " ")
}

// FilterInfo reports how a CSS filter list can be applied. ok is false when
// there is nothing valid to apply. spatial is true when it moves pixels (blur,
// drop-shadow), and spread is how far in pixels it reaches outside its input.
// Without spatial the list maps each color on its own.
func FilterInfo(value string) (spread int, spatial, ok bool) {
	steps, ok := parseFilterSteps(value)
	if !ok {
		return 0, false, false
	}

	for _, step := range steps {
		spatial = spatial || step.name == "blur" || step.name == "drop-shadow"
	}

	return filterSpread(steps), spatial, true
}

// ApplyFilter runs a CSS filter list over img in place and reports whether the
// list was valid. opacity() is skipped: layout folds it into paint opacity.
func ApplyFilter(img *image.NRGBA, value string) bool {
	steps, ok := parseFilterSteps(value)
	if ok {
		applyFilterSteps(img, steps)
	}

	return ok
}
