package masking

import (
	"math"
	"strings"
)

// RectF is a floating-point rectangle in layout or canvas coordinates (y down).
type RectF struct {
	X, Y, W, H float64
}

// BoxChrome holds the border and padding edge widths that inset a border box
// into its padding-box and content-box.
type BoxChrome struct {
	BorderL, BorderR, BorderT, BorderB float64
	PadL, PadR, PadT, PadB             float64
}

// TileAxis describes the laid-out tiles along one axis: first tile origin,
// step between tile origins, tile size, and tile count.
type TileAxis struct {
	First float64
	Step  float64
	Size  float64
	Count int
}

const (
	repeatModeRepeat    = "repeat"
	repeatModeNoRepeat  = "no-repeat"
	repeatModeSpace     = "space"
	repeatModeRound     = "round"
	repeatShorthandPair = 2
	gradientSizePair    = 2
)

// BoxRectForToken resolves a CSS mask-origin or mask-clip reference box
// (border-box, padding-box, or content-box) from border and chrome.
// Tokens with no local geometry (no-clip, fill-box, stroke-box, view-box)
// and empty or unknown tokens fall back to border.
func BoxRectForToken(border RectF, chrome BoxChrome, token string) RectF {
	inset := func(left, top, right, bottom float64) RectF {
		boxW := border.W - left - right
		boxH := border.H - top - bottom
		if boxW < 0 {
			boxW = 0
		}
		if boxH < 0 {
			boxH = 0
		}
		return RectF{X: border.X + left, Y: border.Y + top, W: boxW, H: boxH}
	}

	switch strings.ToLower(strings.TrimSpace(token)) {
	case "padding-box":
		return inset(chrome.BorderL, chrome.BorderT, chrome.BorderR, chrome.BorderB)
	case "content-box":
		return inset(
			chrome.BorderL+chrome.PadL, chrome.BorderT+chrome.PadT,
			chrome.BorderR+chrome.PadR, chrome.BorderB+chrome.PadB,
		)
	default:
		return border
	}
}

// ParseRepeatShorthand splits a CSS mask-repeat or background-repeat shorthand
// into independent horizontal and vertical repeat keywords ("repeat",
// "no-repeat", "space", or "round").
func ParseRepeatShorthand(value string) (string, string) {
	parts := strings.Fields(strings.ToLower(strings.TrimSpace(value)))
	if len(parts) == 0 {
		return repeatModeRepeat, repeatModeRepeat
	}
	if len(parts) >= repeatShorthandPair {
		return normalizeRepeatOrDefault(parts[0]), normalizeRepeatOrDefault(parts[1])
	}
	switch parts[0] {
	case "repeat-x", "repeat-inline":
		return repeatModeRepeat, repeatModeNoRepeat
	case "repeat-y", "repeat-block":
		return repeatModeNoRepeat, repeatModeRepeat
	default:
		mode := normalizeRepeatOrDefault(parts[0])
		return mode, mode
	}
}

func normalizeRepeatOrDefault(value string) string {
	switch value {
	case repeatModeRepeat, repeatModeNoRepeat, repeatModeSpace, repeatModeRound:
		return value
	default:
		return repeatModeRepeat
	}
}

// ResolveTileAxis computes the laid-out TileAxis for one dimension given the
// repeat mode ("repeat", "no-repeat", "space", or "round"), positioned tile
// anchor, origin area [areaStart, areaStart+areaLen), clip area
// [clipStart, clipStart+clipLen), and tile size.
func ResolveTileAxis(
	mode string, anchor, areaStart, areaLen, clipStart, clipLen, tile float64,
) TileAxis {
	if tile <= 0 {
		return TileAxis{First: anchor, Step: tile, Size: tile, Count: 0}
	}
	switch mode {
	case repeatModeRepeat:
		first := tileCoverStart(anchor, clipStart, tile)
		count := int(math.Ceil((clipStart + clipLen - first) / tile))
		if count < 1 {
			count = 1
		}
		return TileAxis{First: first, Step: tile, Size: tile, Count: count}
	case repeatModeSpace:
		count := int(math.Floor(areaLen / tile))
		if count <= 1 {
			return TileAxis{First: anchor, Step: tile, Size: tile, Count: 1}
		}
		gap := (areaLen - float64(count)*tile) / float64(count-1)
		return TileAxis{First: areaStart, Step: tile + gap, Size: tile, Count: count}
	case repeatModeRound:
		count := int(math.Round(areaLen / tile))
		if count < 1 {
			count = 1
		}
		size := areaLen / float64(count)
		return TileAxis{First: areaStart, Step: size, Size: size, Count: count}
	default:
		return TileAxis{First: anchor, Step: tile, Size: tile, Count: 1}
	}
}

func tileCoverStart(pos, coverStart, tile float64) float64 {
	return pos - math.Ceil((pos-coverStart)/tile)*tile
}

// TileLocal returns the offset inside the tile covering pt, or (0, false) when
// pt falls before the first tile, in a space gap, or past the last tile.
func TileLocal(pt float64, axis TileAxis) (float64, bool) {
	if axis.Size <= 0 || axis.Step <= 0 || axis.Count < 1 {
		return 0, false
	}
	rel := pt - axis.First
	if rel < 0 {
		return 0, false
	}
	index := math.Floor(rel / axis.Step)
	if index >= float64(axis.Count) {
		return 0, false
	}
	local := rel - index*axis.Step
	if local < 0 || local >= axis.Size {
		return 0, false
	}
	return local, true
}

// CanvasPixels converts a canvas side length to raster pixels: ceil(side),
// at least 1, and capped at maxPx when maxPx > 0.
func CanvasPixels(side float64, maxPx int) int {
	pixelCount := int(math.Ceil(side))
	if pixelCount < 1 {
		pixelCount = 1
	}
	if maxPx > 0 && pixelCount > maxPx {
		pixelCount = maxPx
	}
	return pixelCount
}

// GradientTileSize resolves a CSS mask-size value for a gradient layer (which
// has no intrinsic size) against originW and originH. One keyword token
// ("auto", "cover", or "contain") yields (originW, originH); one length sets
// the width and keeps originH; two lengths set width then height.
// resolveLen parses a non-keyword length token against the axis origin
// dimension; when nil, cssLength (px and %) is used.
func GradientTileSize(
	size string, originW, originH float64,
	resolveLen func(token string, originDim float64) (float64, bool),
) (float64, float64) {
	if resolveLen == nil {
		resolveLen = defaultGradientLength
	}
	parts := strings.Fields(strings.ToLower(strings.TrimSpace(size)))
	resolve := func(token string, originDim float64) float64 {
		if token == "auto" {
			return originDim
		}
		if length, ok := resolveLen(token, originDim); ok && length > 0 {
			return length
		}
		return originDim
	}

	switch len(parts) {
	case 1:
		switch parts[0] {
		case "auto", "cover", "contain":
			return originW, originH
		default:
			return resolve(parts[0], originW), originH
		}
	case gradientSizePair:
		return resolve(parts[0], originW), resolve(parts[1], originH)
	default:
		return originW, originH
	}
}

func defaultGradientLength(token string, originDim float64) (float64, bool) {
	v, pct, err := cssLength(token)
	if err != nil || v <= 0 {
		return 0, false
	}
	if pct {
		return v * originDim, true
	}
	return v, true
}

// PositionAnchor resolves a CSS mask-position value to the tile anchor point
// inside origin for a tile of size tileW x tileH. parseLen parses a CSS length
// or percentage token into (value, isPercent, ok); when nil, cssLength is used.
// Unparseable values fall back to (origin.X, origin.Y).
func PositionAnchor(
	position string, origin RectF, tileW, tileH float64,
	parseLen func(token string) (float64, bool, bool),
) (float64, float64) {
	xAxis, yAxis, ok := parsePositionWith(position, parseLen)
	if !ok {
		return origin.X, origin.Y
	}
	return origin.X + axisOffsetF(xAxis, origin.W, tileW),
		origin.Y + axisOffsetF(yAxis, origin.H, tileH)
}

func axisOffsetF(axis maskAxisPos, box, tile float64) float64 {
	off := axis.value
	if axis.percent {
		off = axis.value * (box - tile)
	}
	if axis.hasOff && (axis.edge == "right" || axis.edge == "bottom") {
		return (box - tile) - off
	}
	return off
}

func parsePositionWith(
	value string, parseLen func(token string) (float64, bool, bool),
) (maskAxisPos, maskAxisPos, bool) {
	if parseLen == nil {
		xAxis, yAxis, err := maskPosition(value)
		return xAxis, yAxis, err == nil
	}
	parts := strings.Fields(strings.TrimSpace(value))
	switch len(parts) {
	case 1:
		switch strings.ToLower(parts[0]) {
		case "top", "bottom":
			return parsePosPairWith("50%", parts[0], parseLen)
		default:
			return parsePosPairWith(parts[0], "50%", parseLen)
		}
	case maskPosPairTokens:
		t0, t1 := parts[0], parts[1]
		if (isVerticalPosKeyword(t0) && (isHorizontalPosKeyword(t1) || strings.EqualFold(t1, "center"))) ||
			(strings.EqualFold(t0, "center") && isHorizontalPosKeyword(t1)) {
			t0, t1 = t1, t0
		}
		return parsePosPairWith(t0, t1, parseLen)
	case maskPosMinMultiTokens, maskPosMaxMultiTokens:
		return parsePosMultiWith(parts, parseLen)
	default:
		return maskAxisPos{}, maskAxisPos{}, false
	}
}

func parsePosTokenWith(
	tok string, parseLen func(token string) (float64, bool, bool),
) (float64, bool, bool) {
	switch strings.ToLower(tok) {
	case "left", "top":
		return 0, true, true
	case "center":
		return centerPosition, true, true
	case "right", "bottom":
		return 1, true, true
	}
	return parseLen(tok)
}

func parsePosPairWith(
	xTok, yTok string, parseLen func(token string) (float64, bool, bool),
) (maskAxisPos, maskAxisPos, bool) {
	xv, xp, ok := parsePosTokenWith(xTok, parseLen)
	if !ok {
		return maskAxisPos{}, maskAxisPos{}, false
	}
	yv, yp, ok := parsePosTokenWith(yTok, parseLen)
	if !ok {
		return maskAxisPos{}, maskAxisPos{}, false
	}
	return maskAxisPos{value: xv, percent: xp}, maskAxisPos{value: yv, percent: yp}, true
}

func parsePosMultiWith(
	parts []string, parseLen func(token string) (float64, bool, bool),
) (maskAxisPos, maskAxisPos, bool) {
	xAxis := maskAxisPos{value: centerPosition, percent: true}
	yAxis := maskAxisPos{value: centerPosition, percent: true}
	xSet, ySet := false, false

	for i := 0; i < len(parts); {
		tok := strings.ToLower(parts[i])
		switch tok {
		case "left", "right":
			if xSet {
				return maskAxisPos{}, maskAxisPos{}, false
			}
			xSet = true
			xAxis = maskAxisPos{edge: tok, percent: true}
			if tok == "right" {
				xAxis.value = 1
			}
			i++
			if i < len(parts) && !isPosEdgeKeyword(parts[i]) {
				v, pct, ok := parseLen(parts[i])
				if !ok {
					return maskAxisPos{}, maskAxisPos{}, false
				}
				xAxis.value, xAxis.percent, xAxis.hasOff = v, pct, true
				i++
			}
		case "top", "bottom":
			if ySet {
				return maskAxisPos{}, maskAxisPos{}, false
			}
			ySet = true
			yAxis = maskAxisPos{edge: tok, percent: true}
			if tok == "bottom" {
				yAxis.value = 1
			}
			i++
			if i < len(parts) && !isPosEdgeKeyword(parts[i]) {
				v, pct, ok := parseLen(parts[i])
				if !ok {
					return maskAxisPos{}, maskAxisPos{}, false
				}
				yAxis.value, yAxis.percent, yAxis.hasOff = v, pct, true
				i++
			}
		case "center":
			switch {
			case !xSet:
				xSet = true
				xAxis = maskAxisPos{edge: "center", value: centerPosition, percent: true}
			case !ySet:
				ySet = true
				yAxis = maskAxisPos{edge: "center", value: centerPosition, percent: true}
			default:
				return maskAxisPos{}, maskAxisPos{}, false
			}
			i++
		default:
			return maskAxisPos{}, maskAxisPos{}, false
		}
	}

	return xAxis, yAxis, true
}
