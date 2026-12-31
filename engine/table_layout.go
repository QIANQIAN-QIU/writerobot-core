package engine

import (
	"math"
	"strings"

	"github.com/QIANQIAN-QIU/writerobot-core/engine/pymath"
)

const tablePageGapMM = 10.0

func sumSlice(a []float64, n int) float64 {
	if n > len(a) {
		n = len(a)
	}
	s := 0.0
	for i := 0; i < n; i++ {
		s += a[i]
	}
	return s
}

// parseTableLine splits a table line on tabs; an empty line yields one empty cell.
func parseTableLine(line string) []string {
	if line == "" {
		return []string{""}
	}
	return strings.Split(line, "\t")
}

// tableCharAdvance mirrors TableEditor._get_char_advance: glyph advance scaled by
// font size plus the MAX spacing for the character class (deterministic, not RNG).
func tableCharAdvance(font *FontData, layout LayoutParams, ch rune, fontSize float64) float64 {
	if font == nil {
		return fontSize
	}
	em := font.EmSize
	if em == 0 {
		em = 1000.0
	}
	scale := fontSize / em
	cg, ok := font.Chars[ch]
	adv := 600.0
	if ok {
		adv = cg.AdvanceWidth
	}
	spacing := layout.ENCharSpacingMax
	if isCJK(ch) {
		spacing = layout.CNCharSpacingMax
	}
	return adv*scale + spacing
}

// TableLayoutInput bundles everything the table layout algorithm needs.
type TableLayoutInput struct {
	Table    *TableTemplateData
	Lines    []string
	Font     *FontData
	FontSize float64
	Params   WriteParams
	FontMix  []FontMixEntry
	Seed     int
	VAlign   int
	TiltMin  float64
	TiltMax  float64
	Punct    map[string]PunctRule
}

// ComputeTableLayout mirrors TableEditor._recompute_positions and additionally
// derives drawable segments so table output can be previewed and written.
func ComputeTableLayout(in TableLayoutInput) []ProcessedChar {
	d := in.Table
	if d == nil || in.Font == nil {
		return nil
	}
	rowsPP := d.RowCount()
	if rowsPP < 1 {
		return nil
	}
	colPP := d.ColCount()
	pageStep := d.TotalHeight() + tablePageGapMM

	// Row/col cumulative offsets.
	rowY := make([]float64, len(d.Rows)+1)
	for i, v := range d.Rows {
		rowY[i+1] = rowY[i] + v
	}
	colX := make([]float64, len(d.Cols)+1)
	for i, v := range d.Cols {
		colX[i+1] = colX[i] + v
	}

	pool := buildFontMixPool(in.FontMix)
	useMix := len(pool) > 0
	voMin := in.Params.Layout.VerticalOffsetMin
	voMax := in.Params.Layout.VerticalOffsetMax

	var out []ProcessedChar
	globalCharIndex := 0

	for rowIdx, lineStr := range in.Lines {
		pageIdx := rowIdx / rowsPP
		rowInPage := rowIdx % rowsPP
		pageYOffset := float64(pageIdx) * pageStep

		yTop := d.MarginTop + rowY[rowInPage] + pageYOffset
		yBottom := d.MarginTop + rowY[minInt(rowInPage+1, len(rowY)-1)] + pageYOffset
		rowHeight := 10.0
		if rowInPage < len(d.Rows) {
			rowHeight = d.Rows[rowInPage]
		}

		cells := parseTableLine(lineStr)
		for colIdx, content := range cells {
			if colIdx >= colPP {
				break
			}
			if d.IsCellHidden(rowInPage, colIdx) {
				globalCharIndex++
				continue
			}
			if content == "" {
				globalCharIndex++
				continue
			}
			mc := d.GetMergedCell(rowInPage, colIdx)
			var cellLeftX, cellWidth, effYTop, effYBottom, effRowHeight float64
			if mc != nil && mc.Row == rowInPage && mc.Col == colIdx {
				effYTop = d.MarginTop + rowY[mc.Row] + pageYOffset
				effYBottom = d.MarginTop + rowY[minInt(mc.Row+mc.RowSpan, len(rowY)-1)] + pageYOffset
				cellLeftX = d.MarginLeft + colX[mc.Col]
				cellWidth = colX[minInt(mc.Col+mc.ColSpan, len(colX)-1)] - colX[mc.Col]
				effRowHeight = sumSlice(d.Rows, mc.Row+mc.RowSpan) - sumSlice(d.Rows, mc.Row)
			} else if mc != nil {
				globalCharIndex++
				continue
			} else {
				cellLeftX = d.MarginLeft + colX[colIdx]
				cellWidth = d.Cols[colIdx]
				effYTop = yTop
				effYBottom = yBottom
				effRowHeight = rowHeight
			}

			maxFontSize := math.Min(effRowHeight, cellWidth) * 0.85
			effectiveSize := math.Min(in.FontSize, maxFontSize)

			alignment := d.GetCellAlignment(rowInPage, colIdx)
			alignedLeft := cellLeftX
			if alignment != 0 {
				totalTextW := 0.0
				for _, ch := range content {
					totalTextW += tableCharAdvance(in.Font, in.Params.Layout, ch, effectiveSize)
				}
				if alignment == 1 {
					alignedLeft = cellLeftX + (cellWidth-totalTextW)/2.0
				} else if alignment == 2 {
					alignedLeft = cellLeftX + cellWidth - totalTextW
				}
			}

			curX := alignedLeft
			for _, ch := range content {
				rng := pymath.NewRand(int64(globalCharIndex + in.Seed*10000))
				adv := tableCharAdvance(in.Font, in.Params.Layout, ch, effectiveSize)
				if curX+adv > cellLeftX+cellWidth {
					break // overflow: the rest of the cell is not laid out
				}
				leftMargin := rng.Uniform(0.0, 0.5)
				x := curX + leftMargin
				yOff := 0.0
				if voMax > 0 {
					mag := rng.Uniform(voMin, voMax)
					sign := 1.0
					if rowIdx%2 != 0 {
						sign = -1.0
					}
					yOff = mag * sign
				}
				rule, hasRule := in.Punct[string(ch)]
				centerY := effYBottom - effectiveSize/2.0 + yOff // default: bottom aligned
				if hasRule && rule.Alignment == 1 {
					centerY = (effYTop+effYBottom)/2.0 + yOff
				} else if hasRule && rule.Alignment == 2 {
					centerY = effYTop + effectiveSize/2.0 + yOff
				} else if in.VAlign == 1 {
					centerY = (effYTop+effYBottom)/2.0 + yOff
				} else if in.VAlign == 2 {
					centerY = effYTop + effectiveSize/2.0 + yOff
				}

				renderFont := in.Font
				sizeOverride := 0.0
				charEffSize := effectiveSize
				if useMix {
					sel := rng.ChoiceInt(len(pool))
					if sel >= 0 && sel < len(pool) {
						renderFont = pool[sel].font
						sizeOverride = pool[sel].size
						base := in.FontSize
						if sizeOverride > 0 {
							base = sizeOverride
						}
						charEffSize = math.Min(base, maxFontSize)
					}
				}

				pc := ProcessedChar{
					Char: string(ch), CharIndex: globalCharIndex, X: x, Y: centerY,
					LineIdx: rowIdx, PageIdx: pageIdx,
					EffectiveFontSize: charEffSize, CharWidth: adv, CharSpacing: 0,
					VerticalOffset: yOff, CharType: "char",
					FontSizeOverride: sizeOverride,
				}
				if renderFont != nil {
					pc.FontName = renderFont.Name
				}
				var fallbacks []*FontData
				for _, fe := range in.FontMix {
					if fe.Font != nil {
						fallbacks = append(fallbacks, fe.Font)
					}
				}
				pc.Segments = tableCharSegments(renderFont, ch, x, centerY, charEffSize,
					sizeOverride, rule, hasRule, in.TiltMin, in.TiltMax, in.Seed, globalCharIndex, fallbacks)
				out = append(out, pc)
				globalCharIndex++
				curX += adv
			}
		}
	}
	return out
}

type fontPoolItem struct {
	font *FontData
	size float64
}

func buildFontMixPool(entries []FontMixEntry) []fontPoolItem {
	var pool []fontPoolItem
	for _, e := range entries {
		if e.Font == nil {
			continue
		}
		ratio := e.Ratio
		if ratio < 1 {
			ratio = 1
		}
		for i := 0; i < ratio; i++ {
			pool = append(pool, fontPoolItem{e.Font, e.FontSize})
		}
	}
	return pool
}

// tableCharSegments reproduces TableEditor._draw_chars + _render_gcode_char:
// glyph points are tilted around the font origin, then normalised by min x and
// vertical mid, scaled by effective size (plus punctuation scale), and placed at
// (x, centerY). Pen-up travel gaps are emitted as non-draw segments so G-code
// lifts between strokes.
func tableCharSegments(font *FontData, ch rune, x, centerY, effSize, sizeOverride float64,
	rule PunctRule, hasRule bool, tiltMin, tiltMax float64, seed, charIndex int, fallbacks []*FontData) []Segment {
	if isPythonSpace(ch) {
		return nil
	}
	var g GlyphPoints
	if font != nil {
		g = font.Glyph(ch)
	}
	if len(g.X) == 0 {
		// Python table renderer falls back through the mix fonts when the chosen
		// (or primary) font lacks the glyph.
		for _, fb := range fallbacks {
			if fb == nil {
				continue
			}
			if cand := fb.Glyph(ch); len(cand.X) > 0 {
				font = fb
				g = cand
				break
			}
		}
	}
	if font == nil || len(g.X) == 0 {
		return nil
	}
	em := font.EmSize
	if em == 0 {
		em = 1000.0
	}
	drawSize := effSize
	if sizeOverride > 0 {
		drawSize = sizeOverride
	}
	scale := drawSize / em
	if hasRule {
		scale *= rule.Scale
	}
	// Tilt: fresh RNG seeded by char index, first draw is the tilt angle.
	rng := pymath.NewRand(int64(charIndex + seed*10000))
	tilt := rng.Uniform(tiltMin, tiltMax)
	rad := tilt * math.Pi / 180.0
	cosA, sinA := math.Cos(rad), math.Sin(rad)

	type pt struct {
		x, y  float64
		isMove bool
	}
	pts := make([]pt, len(g.X))
	minX, minY, maxY := math.Inf(1), math.Inf(1), math.Inf(-1)
	for i := range g.X {
		px, py := g.X[i], g.Y[i]
		if tilt != 0 {
			px, py = px*cosA-py*sinA, px*sinA+py*cosA
		}
		pts[i] = pt{px, py, g.Types[i] == PathMoveTo}
		if px < minX {
			minX = px
		}
		if py < minY {
			minY = py
		}
		if py > maxY {
			maxY = py
		}
	}
	centerFontY := (minY + maxY) / 2.0

	toScreen := func(p pt) (float64, float64) {
		return x + (p.x-minX)*scale, centerY + (p.y-centerFontY)*scale
	}
	var segs []Segment
	var prevX, prevY float64
	hasPrev := false
	penDown := false
	for _, p := range pts {
		sx, sy := toScreen(p)
		if p.isMove {
			if hasPrev {
				// Travel gap: keep pen state explicit for the G-code emitter.
				segs = append(segs, Segment{X1: sx, Y1: sy, X2: sx, Y2: sy, Draw: 0})
				penDown = false
			}
			prevX, prevY, hasPrev = sx, sy, true
			continue
		}
		if hasPrev {
			segs = append(segs, Segment{X1: prevX, Y1: prevY, X2: sx, Y2: sy, Draw: 1})
			penDown = true
			_ = penDown
		}
		prevX, prevY, hasPrev = sx, sy, true
	}
	return segs
}

// TableMachineData converts page-pageIdx table positions into paper-frame then machine coordinates.
func TableMachineData(chars []ProcessedChar, table *TableTemplateData, pageIdx int, axis *AxisConfig) []ProcessedChar {
	if table == nil {
		return chars
	}
	dy := float64(pageIdx) * (table.TotalHeight() + tablePageGapMM)
	out := make([]ProcessedChar, 0, len(chars))
	for _, c := range chars {
		if c.PageIdx != pageIdx {
			continue
		}
		cp := c
		cp.Y -= dy
		segs := make([]Segment, len(c.Segments))
		for i, s := range c.Segments {
			s.Y1 -= dy
			s.Y2 -= dy
			segs[i] = s
		}
		cp.Segments = segs
		if c.HasBBox {
			cp.BBox[1] -= dy
			cp.BBox[3] -= dy
		}
		if axis != nil {
			cp.X, cp.Y = MapPoint(cp.X, cp.Y, *axis)
			for i := range segs {
				segs[i].X1, segs[i].Y1 = MapPoint(segs[i].X1, segs[i].Y1, *axis)
				segs[i].X2, segs[i].Y2 = MapPoint(segs[i].X2, segs[i].Y2, *axis)
			}
			cp.Segments = segs
		}
		out = append(out, cp)
	}
	return out
}

// TableTextLines converts a table document (rows joined by newline, cells by tab)
// into the per-row line array expected by ComputeTableLayout, padded to pages*rows.
func TableTextLines(text string, table *TableTemplateData, pageCount int) []string {
	if table == nil {
		return strings.Split(text, "\n")
	}
	if pageCount < 1 {
		pageCount = 1
	}
	total := pageCount * table.RowCount()
	var lines []string
	if text != "" {
		lines = strings.Split(text, "\n")
	}
	for len(lines) < total {
		lines = append(lines, "")
	}
	if len(lines) > total {
		lines = lines[:total]
	}
	return lines
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
