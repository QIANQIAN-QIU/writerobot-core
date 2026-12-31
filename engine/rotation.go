package engine

// ShouldRotatePage mirrors RotationProcessor.should_rotate_page.
// rotateMode: 0=none, 1=all, 2=odd pages (1-based), 3=even pages (1-based).
func ShouldRotatePage(pageIdx, rotateMode int, rotate180, rotateOdd, rotateEven bool) bool {
	switch rotateMode {
	case 1:
		return true
	case 2:
		return pageIdx%2 == 0
	case 3:
		return pageIdx%2 == 1
	default:
		return rotate180
	}
}

// RotateSegments reflects each segment through the page centre (180 degrees).
func RotateSegments(segs []Segment, cx, cy float64) []Segment {
	out := make([]Segment, len(segs))
	for i, s := range segs {
		out[i] = Segment{
			X1: 2*cx - s.X1, Y1: 2*cy - s.Y1,
			X2: 2*cx - s.X2, Y2: 2*cy - s.Y2,
			Draw: s.Draw,
		}
	}
	return out
}
