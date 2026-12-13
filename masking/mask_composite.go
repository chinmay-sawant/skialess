package masking

import "strings"

// CombineAlpha folds a source mask alpha onto a destination alpha (both in
// [0, 1]) under a CSS mask-composite operator (add, subtract, intersect,
// exclude).
func CombineAlpha(source, destination float64, mode string) float64 {
	s := max(0, min(1, source))
	d := max(0, min(1, destination))
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "subtract":
		return max(0, min(1, s*(1-d)))
	case "intersect":
		return max(0, min(1, s*d))
	case "exclude":
		return max(0, min(1, s*(1-d)+d*(1-s)))
	default:
		return max(0, min(1, s+d*(1-s)))
	}
}

func combineMask(source, destination uint8, mode string) uint8 {
	s, d := float64(source)/channelMax, float64(destination)/channelMax
	return channel(CombineAlpha(s, d, mode))
}
