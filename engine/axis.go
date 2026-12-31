package engine

// MapPoint maps a point from paper/virtual coordinates into machine coordinates.
// It only swaps/flips axes, so applying it twice is an involution (returns paper frame).
func MapPoint(x, y float64, axis AxisConfig) (float64, float64) {
	up := axis.Up
	if up == "" {
		up = "Y+"
	}
	right := axis.Right
	if right == "" {
		right = "X+"
	}
	opposite := func(a string) string {
		if len(a) < 2 {
			return a
		}
		if a[1] == '+' {
			return a[:1] + "-"
		}
		return a[:1] + "+"
	}
	down := opposite(up)
	rightSign := 1.0
	if len(right) >= 2 && right[1] == '-' {
		rightSign = -1.0
	}
	downSign := 1.0
	if len(down) >= 2 && down[1] == '-' {
		downSign = -1.0
	}
	rightAxis, downAxis := right[:1], down[:1]
	switch {
	case rightAxis == "X" && downAxis == "Y":
		return rightSign * x, downSign * y
	case rightAxis == "Y" && downAxis == "X":
		return rightSign * y, downSign * x
	case rightAxis == "X" && downAxis == "X":
		return rightSign * x, downSign * y
	case rightAxis == "Y" && downAxis == "Y":
		return rightSign * y, downSign * x
	default:
		return x, y
	}
}
