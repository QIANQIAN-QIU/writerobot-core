package engine

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	reSimX = regexp.MustCompile(`X(-?\d+(?:\.\d+)?)`)
	reSimY = regexp.MustCompile(`Y(-?\d+(?:\.\d+)?)`)
	reSimZ = regexp.MustCompile(`Z(-?\d+(?:\.\d+)?)`)
)

// WriteTrace is the pen replay of a G-code program.
type WriteTrace struct {
	Draw   []Segment `json:"draw"`
	Travel []Segment `json:"travel"`
	Points [][2]float64 `json:"points"`
	Lifts  int       `json:"lifts"`
}

// InkLength returns the total drawn distance in mm.
func (t WriteTrace) InkLength() float64 {
	sum := 0.0
	for _, s := range t.Draw {
		sum += math.Hypot(s.X2-s.X1, s.Y2-s.Y1)
	}
	return sum
}

// Bounds returns (minX, minY, maxX, maxY) of all visited points.
func (t WriteTrace) Bounds() [4]float64 {
	if len(t.Points) == 0 {
		return [4]float64{}
	}
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, p := range t.Points {
		if p[0] < minX { minX = p[0] }
		if p[0] > maxX { maxX = p[0] }
		if p[1] < minY { minY = p[1] }
		if p[1] > maxY { maxY = p[1] }
	}
	return [4]float64{minX, minY, maxX, maxY}
}

// Simulate replays pen up/down from G-code.
// Z convention: pen_down_z (5.0) > pen_up_z (0.0); never infer pen state from Z magnitude.
func Simulate(gcode []string, penUpZ, penDownZ float64) WriteTrace {
	var t WriteTrace
	penDown := false
	var cur *[2]float64
	for _, raw := range gcode {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "M") {
			continue
		}
		if !strings.HasPrefix(line, "G0") && !strings.HasPrefix(line, "G1") {
			continue
		}
		mz := reSimZ.FindStringSubmatch(line)
		if mz != nil {
			z, _ := strconv.ParseFloat(mz[1], 64)
			newDown := penDown
			if math.Abs(z-penDownZ) < 1e-6 {
				newDown = true
			} else if math.Abs(z-penUpZ) < 1e-6 {
				newDown = false
			}
			if newDown && !penDown {
				t.Lifts++
			}
			penDown = newDown
		}
		mx, my := reSimX.FindStringSubmatch(line), reSimY.FindStringSubmatch(line)
		if mx == nil && my == nil {
			continue
		}
		nx, ny := 0.0, 0.0
		if cur != nil {
			nx, ny = cur[0], cur[1]
		}
		if mx != nil {
			nx, _ = strconv.ParseFloat(mx[1], 64)
		}
		if my != nil {
			ny, _ = strconv.ParseFloat(my[1], 64)
		}
		nxt := [2]float64{nx, ny}
		if cur != nil {
			seg := Segment{X1: cur[0], Y1: cur[1], X2: nx, Y2: ny}
			if penDown {
				seg.Draw = 1
				t.Draw = append(t.Draw, seg)
			} else {
				t.Travel = append(t.Travel, seg)
			}
		}
		c := nxt
		cur = &c
		t.Points = append(t.Points, nxt)
	}
	return t
}

// RemapToPaper applies the axis involution to return machine coordinates to paper frame.
func RemapToPaper(trace WriteTrace, axis AxisConfig) WriteTrace {
	out := WriteTrace{Lifts: trace.Lifts}
	mapSeg := func(s Segment) Segment {
		x1, y1 := MapPoint(s.X1, s.Y1, axis)
		x2, y2 := MapPoint(s.X2, s.Y2, axis)
		return Segment{X1: x1, Y1: y1, X2: x2, Y2: y2, Draw: s.Draw}
	}
	for _, s := range trace.Draw {
		out.Draw = append(out.Draw, mapSeg(s))
	}
	for _, s := range trace.Travel {
		out.Travel = append(out.Travel, mapSeg(s))
	}
	for _, p := range trace.Points {
		x, y := MapPoint(p[0], p[1], axis)
		out.Points = append(out.Points, [2]float64{x, y})
	}
	return out
}

// PointsOutside returns points outside [0,paperW] x [0,paperH].
func PointsOutside(points [][2]float64, paperW, paperH float64) [][2]float64 {
	var out [][2]float64
	for _, p := range points {
		if p[0] < 0 || p[0] > paperW || p[1] < 0 || p[1] > paperH {
			out = append(out, p)
		}
	}
	return out
}

// MaxDeviation compares preview segments against drawn segments in order.
func MaxDeviation(preview []Segment, draw []Segment) float64 {
	n := len(preview)
	if len(draw) < n {
		n = len(draw)
	}
	worst := 0.0
	for i := 0; i < n; i++ {
		a, b := preview[i], draw[i]
		for _, d := range []float64{math.Abs(a.X1 - b.X1), math.Abs(a.Y1 - b.Y1),
			math.Abs(a.X2 - b.X2), math.Abs(a.Y2 - b.Y2)} {
			if d > worst {
				worst = d
			}
		}
	}
	return worst
}
