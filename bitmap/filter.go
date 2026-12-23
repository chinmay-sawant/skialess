package bitmap

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"golang.org/x/image/colornames"
)

// CSS filter functions (Filter Effects Module Level 1), applied to a group's
// layer in the order the list names them.

// filterStep is one function of a filter list.
type filterStep struct {
	name   string
	amount float64     // blur radius and shadow sigma in pixels, angle in radians, or amount
	dx, dy int         // drop-shadow offset
	color  color.NRGBA // drop-shadow color
}

const (
	maxFilterBlurPx  = 64
	maxShadowSigmaPx = 64
	gaussianReach    = 3 // sigmas a blur spreads
)

// parseFilterSteps reads a filter list. An unknown function or a bad argument
// makes the whole list invalid, as in CSS.
func parseFilterSteps(value string) ([]filterStep, bool) {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "none") {
		return nil, false
	}

	var steps []filterStep

	for _, call := range splitTopLevel(value, ' ') {
		name, args, ok := strings.Cut(call, "(")
		if !ok || !strings.HasSuffix(args, ")") {
			return nil, false
		}

		step, ok := parseFilterStep(strings.ToLower(name), strings.TrimSpace(strings.TrimSuffix(args, ")")))
		if !ok {
			return nil, false
		}

		steps = append(steps, step)
	}

	return steps, len(steps) > 0
}

// splitTopLevel splits at sep outside parentheses and drops empty parts.
func splitTopLevel(value string, sep byte) []string {
	var parts []string

	depth, start := 0, 0
	add := func(end int) {
		if part := strings.TrimSpace(value[start:end]); part != "" {
			parts = append(parts, part)
		}
	}

	for i := range len(value) {
		switch value[i] {
		case '(':
			depth++
		case ')':
			depth--
		case sep:
			if depth == 0 {
				add(i)
				start = i + 1
			}
		}
	}

	add(len(value))

	return parts
}

func parseFilterStep(name, args string) (filterStep, bool) {
	step := filterStep{name: name}
	ok := true

	switch name {
	case "blur":
		step.amount, ok = filterLength(args)
		ok = ok && step.amount >= 0
		step.amount = min(step.amount, maxFilterBlurPx)
	case "drop-shadow":
		return parseDropShadow(args)
	case "hue-rotate":
		step.amount, ok = filterAngle(args)
	case "brightness", "contrast", "saturate", "grayscale", "sepia", "invert", "opacity":
		step.amount, ok = filterAmount(args)
		if name == "grayscale" || name == "sepia" || name == "invert" || name == "opacity" {
			step.amount = min(step.amount, 1)
		}
	default:
		return step, false
	}

	return step, ok
}

// filterAmount reads a number or percentage; an omitted one is 1.
func filterAmount(args string) (float64, bool) {
	if args == "" {
		return 1, true
	}

	scale := 1.0
	if strings.HasSuffix(args, "%") {
		args, scale = strings.TrimSuffix(args, "%"), 0.01
	}

	v, err := strconv.ParseFloat(args, 64)

	return v * scale, err == nil && v >= 0 && !math.IsInf(v, 0)
}

// filterLength reads a px or pt length (one CSS px is one pixel here) or 0.
func filterLength(value string) (float64, bool) {
	if value == "" {
		return 0, true
	}

	value = strings.ToLower(value)
	scale := 1.0

	switch {
	case strings.HasSuffix(value, "px"):
		value = strings.TrimSuffix(value, "px")
	case strings.HasSuffix(value, "pt"):
		value, scale = strings.TrimSuffix(value, "pt"), pxPerPt
	case value != "0":
		return 0, false
	}

	v, err := strconv.ParseFloat(value, 64)

	return v * scale, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
}

func filterAngle(value string) (float64, bool) {
	value = strings.ToLower(value)
	if value == "" || value == "0" {
		return 0, true
	}

	for _, unit := range []struct {
		suffix string
		radian float64
	}{{"grad", math.Pi / 200}, {"turn", 2 * math.Pi}, {"deg", math.Pi / 180}, {"rad", 1}} {
		if number, ok := strings.CutSuffix(value, unit.suffix); ok {
			v, err := strconv.ParseFloat(number, 64)

			return v * unit.radian, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
		}
	}

	return 0, false
}

// parseDropShadow reads "color? x y blur? color?". A missing color, or
// currentcolor, paints black: the group does not carry the element's color.
func parseDropShadow(args string) (filterStep, bool) {
	step := filterStep{name: "drop-shadow", color: color.NRGBA{A: channelMax}}

	var lengths []float64

	for _, token := range splitTopLevel(args, ' ') {
		if v, ok := filterLength(token); ok {
			lengths = append(lengths, v)

			continue
		}

		c, ok := filterColor(token)
		if !ok {
			return step, false
		}

		step.color = c
	}

	if len(lengths) < 2 || len(lengths) > 3 {
		return step, false
	}

	step.dx, step.dy = int(math.Round(lengths[0])), int(math.Round(lengths[1]))

	if len(lengths) == 3 {
		if lengths[2] < 0 {
			return step, false
		}

		step.amount = min(lengths[2], maxShadowSigmaPx)
	}

	return step, true
}

// filterColor reads a named, #hex, rgb() or rgba() color.
func filterColor(value string) (color.NRGBA, bool) {
	value = strings.ToLower(value)

	switch value {
	case "currentcolor":
		return color.NRGBA{A: channelMax}, true
	case "transparent":
		return color.NRGBA{}, true
	}

	if c, ok := colornames.Map[value]; ok {
		return color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}, true
	}

	if hex, ok := strings.CutPrefix(value, "#"); ok {
		return hexColor(hex)
	}

	inner, ok := strings.CutPrefix(value, "rgba(")
	if !ok {
		inner, ok = strings.CutPrefix(value, "rgb(")
	}

	if !ok || !strings.HasSuffix(inner, ")") {
		return color.NRGBA{}, false
	}

	fields := strings.FieldsFunc(strings.TrimSuffix(inner, ")"), func(r rune) bool {
		return r == ',' || r == ' ' || r == '/'
	})
	if len(fields) != 3 && len(fields) != 4 {
		return color.NRGBA{}, false
	}

	out := [4]float64{0, 0, 0, 1}

	for i, field := range fields {
		number, percent := strings.CutSuffix(field, "%")

		v, err := strconv.ParseFloat(number, 64)
		if err != nil {
			return color.NRGBA{}, false
		}

		switch {
		case percent:
			v /= 100
		case i < 3:
			v /= channelMax
		}

		out[i] = v
	}

	return color.NRGBA{R: unit(out[0]), G: unit(out[1]), B: unit(out[2]), A: unit(out[3])}, true
}

func hexColor(hex string) (color.NRGBA, bool) {
	if len(hex) == 3 || len(hex) == 4 {
		var long strings.Builder
		for _, r := range hex {
			long.WriteRune(r)
			long.WriteRune(r)
		}

		hex = long.String()
	}

	if len(hex) == 6 {
		hex += "ff"
	}

	v, err := strconv.ParseUint(hex, 16, 32)
	if len(hex) != 8 || err != nil {
		return color.NRGBA{}, false
	}

	return color.NRGBA{R: uint8(v >> 24), G: uint8(v >> 16), B: uint8(v >> 8), A: uint8(v)}, true
}

// unit maps 0..1 to a channel.
func unit(v float64) uint8 {
	return uint8(math.Round(max(0, min(1, v)) * channelMax))
}

// filterSpread is how far outside its input a filter list can paint.
func filterSpread(steps []filterStep) int {
	spread := 0

	for _, step := range steps {
		switch step.name {
		case "blur":
			spread += int(math.Ceil(gaussianReach * step.amount))
		case "drop-shadow":
			spread += max(abs(step.dx), abs(step.dy)) + int(math.Ceil(gaussianReach*step.amount))
		}
	}

	return spread
}

func abs(v int) int { return max(v, -v) }

// applyFilterSteps runs the list over a layer in place.
func applyFilterSteps(layer *image.NRGBA, steps []filterStep) {
	for _, step := range steps {
		switch step.name {
		case "blur":
			applyLayerBlur(layer, step.amount)
		case "drop-shadow":
			applyDropShadow(layer, step)
		case "opacity":
			// Layout already multiplies it into the element's and its
			// descendants' paint opacity.
		default:
			applyColorMatrix(layer, filterMatrix(step))
		}
	}
}

// filterMatrix is the color matrix of one function: three rows of red, green,
// blue and offset, on channels 0..1.
func filterMatrix(step filterStep) [3][4]float64 {
	a := step.amount

	switch step.name {
	case "brightness":
		return [3][4]float64{{a, 0, 0, 0}, {0, a, 0, 0}, {0, 0, a, 0}}
	case "contrast":
		off := 0.5 - 0.5*a

		return [3][4]float64{{a, 0, 0, off}, {0, a, 0, off}, {0, 0, a, off}}
	case "invert":
		s := 1 - 2*a

		return [3][4]float64{{s, 0, 0, a}, {0, s, 0, a}, {0, 0, s, a}}
	case "saturate":
		return saturateMatrix(a)
	case "grayscale":
		g := 1 - a

		return [3][4]float64{
			{0.2126 + 0.7874*g, 0.7152 - 0.7152*g, 0.0722 - 0.0722*g, 0},
			{0.2126 - 0.2126*g, 0.7152 + 0.2848*g, 0.0722 - 0.0722*g, 0},
			{0.2126 - 0.2126*g, 0.7152 - 0.7152*g, 0.0722 + 0.9278*g, 0},
		}
	case "sepia":
		s := 1 - a

		return [3][4]float64{
			{0.393 + 0.607*s, 0.769 - 0.769*s, 0.189 - 0.189*s, 0},
			{0.349 - 0.349*s, 0.686 + 0.314*s, 0.168 - 0.168*s, 0},
			{0.272 - 0.272*s, 0.534 - 0.534*s, 0.131 + 0.869*s, 0},
		}
	default: // hue-rotate
		c, s := math.Cos(a), math.Sin(a)

		return [3][4]float64{
			{0.213 + 0.787*c - 0.213*s, 0.715 - 0.715*c - 0.715*s, 0.072 - 0.072*c + 0.928*s, 0},
			{0.213 - 0.213*c + 0.143*s, 0.715 + 0.285*c + 0.140*s, 0.072 - 0.072*c - 0.283*s, 0},
			{0.213 - 0.213*c - 0.787*s, 0.715 - 0.715*c + 0.715*s, 0.072 + 0.928*c + 0.072*s, 0},
		}
	}
}

func saturateMatrix(a float64) [3][4]float64 {
	return [3][4]float64{
		{0.213 + 0.787*a, 0.715 - 0.715*a, 0.072 - 0.072*a, 0},
		{0.213 - 0.213*a, 0.715 + 0.285*a, 0.072 - 0.072*a, 0},
		{0.213 - 0.213*a, 0.715 - 0.715*a, 0.072 + 0.928*a, 0},
	}
}

func applyColorMatrix(layer *image.NRGBA, m [3][4]float64) {
	pix := layer.Pix

	for i := 0; i+3 < len(pix); i += 4 {
		if pix[i+3] == 0 {
			continue
		}

		r, g, b := float64(pix[i])/channelMax, float64(pix[i+1])/channelMax, float64(pix[i+2])/channelMax
		for c := range m {
			pix[i+c] = unit(m[c][0]*r + m[c][1]*g + m[c][2]*b + m[c][3])
		}
	}
}

// applyLayerBlur is the Gaussian of blur(), on premultiplied channels.
func applyLayerBlur(layer *image.NRGBA, sigma float64) {
	if sigma <= 0 {
		return
	}

	width, height := layer.Rect.Dx(), layer.Rect.Dy()

	var planes [4][]float64
	for c := range planes {
		planes[c] = make([]float64, width*height)
	}

	for y := range height {
		for x := range width {
			p, i := y*layer.Stride+x*4, y*width+x
			alpha := float64(layer.Pix[p+3]) / channelMax

			for c := range 3 {
				planes[c][i] = float64(layer.Pix[p+c]) / channelMax * alpha
			}

			planes[3][i] = alpha
		}
	}

	for _, plane := range planes {
		gaussianBlur(plane, width, height, sigma)
	}

	for y := range height {
		for x := range width {
			p, i := y*layer.Stride+x*4, y*width+x
			alpha := planes[3][i]

			for c := range 3 {
				if alpha > 0 {
					layer.Pix[p+c] = unit(planes[c][i] / alpha)
				}
			}

			layer.Pix[p+3] = unit(alpha)
		}
	}
}

// applyDropShadow puts a blurred, offset, recolored copy of the layer's alpha
// beneath the layer.
func applyDropShadow(layer *image.NRGBA, step filterStep) {
	bounds := layer.Rect
	width, height := bounds.Dx(), bounds.Dy()
	alpha := make([]float64, width*height)

	for y := range height {
		for x := range width {
			sx, sy := x-step.dx, y-step.dy
			if sx >= 0 && sy >= 0 && sx < width && sy < height {
				alpha[y*width+x] = float64(layer.Pix[sy*layer.Stride+sx*4+3]) / channelMax
			}
		}
	}

	gaussianBlur(alpha, width, height, step.amount)

	tint := float64(step.color.A) / channelMax

	for y := range height {
		for x := range width {
			i := y*layer.Stride + x*4
			over := float64(layer.Pix[i+3]) / channelMax
			under := alpha[y*width+x] * tint * (1 - over)
			out := over + under

			if under <= 0 {
				continue
			}

			for c, shadow := range [3]uint8{step.color.R, step.color.G, step.color.B} {
				layer.Pix[i+c] = uint8(math.Round((float64(layer.Pix[i+c])*over + float64(shadow)*under) / out))
			}

			layer.Pix[i+3] = unit(out)
		}
	}
}

// gaussianBlur blurs a plane by sigma, treating outside as zero.
func gaussianBlur(plane []float64, width, height int, sigma float64) {
	if sigma <= 0 {
		return
	}

	reach := int(math.Ceil(gaussianReach * sigma))
	kernel := make([]float64, 2*reach+1)
	sum := 0.0

	for i := range kernel {
		d := float64(i - reach)
		kernel[i] = math.Exp(-d * d / (2 * sigma * sigma))
		sum += kernel[i]
	}

	line := make([]float64, max(width, height))
	pass := func(start, stride, n int) {
		for i := range n {
			line[i] = plane[start+i*stride]
		}

		for i := range n {
			v := 0.0
			for k := max(0, reach-i); k < len(kernel) && i+k-reach < n; k++ {
				v += line[i+k-reach] * kernel[k]
			}

			plane[start+i*stride] = v / sum
		}
	}

	for y := range height {
		pass(y*width, 1, width)
	}

	for x := range width {
		pass(x, width, height)
	}
}
