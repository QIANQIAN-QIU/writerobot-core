package engine

import (
	"unicode/utf8"
	"math"
	"unicode"

	"github.com/QIANQIAN-QIU/writerobot-core/engine/pymath"
)

// Segment is a pen stroke in absolute millimetres.
type Segment struct {
	X1   float64 `json:"x1"`
	Y1   float64 `json:"y1"`
	X2   float64 `json:"x2"`
	Y2   float64 `json:"y2"`
	Draw float64 `json:"draw"`
}

// ProcessedChar mirrors font_rendering_pipeline.ProcessedChar.
type ProcessedChar struct {
	Char              string    `json:"char"`
	CharIndex         int       `json:"char_index"`
	X                 float64   `json:"x"`
	Y                 float64   `json:"y"`
	LineIdx           int       `json:"line_idx"`
	PageIdx           int       `json:"page_idx"`
	EffectiveFontSize float64   `json:"effective_font_size"`
	CharWidth         float64   `json:"char_width"`
	CharSpacing       float64   `json:"char_spacing"`
	VerticalOffset    float64   `json:"vertical_offset"`
	TiltAngle         float64   `json:"tilt_angle"`
	Segments          []Segment `json:"segments"`
	BBox              [4]float64 `json:"bbox"`
	HasBBox           bool      `json:"has_bbox"`
	CharType          string    `json:"char_type"`
	FontName          string    `json:"font_name"`
	FontSizeOverride  float64   `json:"font_size_override"`
}

// CharMetrics is the first-pass, coordinate-free layout description.
type CharMetrics struct {
	char              rune
	fontData          *FontData
	effectiveFontSize float64
	baseFontSize      float64 // before punctuation scaling; used for punct alignment
	charWidth         float64
	charSpacing       float64
	yOffset           float64
	tiltAngle         float64
	charType          string
	fontSizeOverride  float64
	adjust            *CharAdjustment
}

// FontMixEntry is one weighted font in a mixed-font pool.
type FontMixEntry struct {
	Font     *FontData `json:"-"`
	Ratio    int       `json:"ratio"`
	FontSize float64   `json:"font_size"`
}

// Pipeline is the single layout engine shared by screen rendering and G-code.
type Pipeline struct {
	Font       *FontData
	Rules      *WritingRules
	Axis       AxisConfig
	HasAxis    bool
	RefreshSeed int
	CharAdjustments map[string]*CharAdjustment
	FontMix    []FontMixEntry
	FontsByName map[string]*FontData
	// CharSizes maps text rune offsets (in the layout string) to per-character
	// font sizes in mm, giving Word-like independent sizing per glyph.
	CharSizes  map[int]float64
	CharVAligns map[int]int   // joined offset -> 0 bottom, 1 center, 2 top
	DistributeRanges [][2]int // joined offset ranges [lo, hi) spread across row
	lastChars  []ProcessedChar
	fontCache  map[string]*FontData
}

func (p *Pipeline) fontForAdjustment(adj *CharAdjustment) *FontData {
	if adj == nil {
		return nil
	}
	if adj.FontName != "" && p.FontsByName != nil {
		if fd, ok := p.FontsByName[adj.FontName]; ok && fd != nil {
			return fd
		}
	}
	if adj.FontPath == "" {
		return nil
	}
	if p.fontCache == nil {
		p.fontCache = map[string]*FontData{}
	}
	if fd, ok := p.fontCache[adj.FontPath]; ok {
		return fd
	}
	fd, err := LoadFont(adj.FontPath)
	if err != nil {
		return nil
	}
	p.fontCache[adj.FontPath] = fd
	return fd
}

// NewPipeline creates a pipeline with default settings.
func NewPipeline() *Pipeline {
	return &Pipeline{CharAdjustments: make(map[string]*CharAdjustment)}
}

func isCJK(r rune) bool {
	return (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0x3400 && r <= 0x4DBF)
}

func isPythonSpace(r rune) bool {
	return unicode.IsSpace(r)
}

// punctRule returns the punctuation scale/alignment override for r, if any.
// These rules apply in lined, grid and table layouts alike and take precedence
// over the home page's per-character alignment controls.
func (p *Pipeline) punctRule(r rune) (PunctRule, bool) {
	if p.Rules == nil || p.Rules.PunctRules == nil {
		return PunctRule{}, false
	}
	rule, ok := p.Rules.PunctRules[string(r)]
	if !ok || rule.Scale <= 0 {
		return PunctRule{}, false
	}
	return rule, true
}

func (p *Pipeline) lineOffset(lineIdx int, lineWidth, avail float64) float64 {
	r := p.Rules
	if r == nil {
		return 0
	}
	indent := 0.0
	if r.FirstLineIndentEnabled && p.isParagraphStart(lineIdx) {
		indent = math.Max(0, r.FirstLineIndent)
	}
	align := 0
	if lineIdx < len(r.LineAlignments) {
		align = r.LineAlignments[lineIdx]
	}
	if align != 1 && align != 2 {
		align = r.DefaultAlignment
	}
	availEff := math.Max(0, avail-indent)
	switch align {
	case 1:
		return indent + math.Max(0, (availEff-lineWidth)/2.0)
	case 2:
		return indent + math.Max(0, availEff-lineWidth)
	default:
		return indent
	}
}

func (p *Pipeline) isParagraphStart(lineIdx int) bool {
	r := p.Rules
	if lineIdx <= 0 || r == nil {
		return true
	}
	bt := r.LineBreakTypes
	if len(bt) == 0 || lineIdx-1 >= len(bt) {
		return true
	}
	return bt[lineIdx-1] == "\r" || bt[lineIdx-1] == "\n"
}

func (p *Pipeline) spaceWidth(r rune) float64 {
	if p.Rules == nil {
		return 5.0
	}
	ru := p.Rules
	if r == '\t' {
		return (ru.TabWidthMin + ru.TabWidthMax) / 2.0
	}
	if isCJK(r) {
		return (ru.CNSpaceWidthMin + ru.CNSpaceWidthMax) / 2.0
	}
	return (ru.ENSpaceWidthMin + ru.ENSpaceWidthMax) / 2.0
}

func (p *Pipeline) charSpacing(r rune, rng *pymath.Rand) float64 {
	if isPythonSpace(r) || p.Rules == nil {
		return 0
	}
	ru := p.Rules
	if isCJK(r) {
		return rng.Uniform(ru.CNCharSpacingMin, ru.CNCharSpacingMax)
	}
	return rng.Uniform(ru.ENCharSpacingMin, ru.ENCharSpacingMax)
}

func (p *Pipeline) charAdvanceMM(r rune, fd *FontData, fontSize float64) float64 {
	// Grid paper: one character per square regardless of glyph width (digit vs CJK).
	if p.Rules != nil && p.Rules.IsGridMode && p.Rules.ColSpacing > 0 {
		return p.Rules.ColSpacing
	}
	if isPythonSpace(r) {
		return p.spaceWidth(r)
	}
	if fd == nil {
		return 600.0 * fontSize / 1000.0
	}
	cg, ok := fd.Chars[r]
	if !ok {
		return fd.DefaultAdvanceWidth * fontSize / 1000.0
	}
	em := fd.EmSize
	if em <= 0 {
		em = 1000.0
	}
	return cg.AdvanceWidth * fontSize / em
}

func (p *Pipeline) resolveChar(r rune, rng *pymath.Rand, lineIdx, globalOffset int) CharMetrics {
	if isPythonSpace(r) {
		return CharMetrics{
			char: r, fontData: p.Font, effectiveFontSize: p.Rules.FontSize,
			charWidth: p.spaceWidth(r), charType: map[bool]string{true: "tab", false: "space"}[r == '\t'],
		}
	}
	fd := p.Font
	sizeOverride := 0.0
	if len(p.FontMix) > 0 {
		type poolItem struct {
			fd   *FontData
			size float64
		}
		var pool []poolItem
		for _, e := range p.FontMix {
			ratio := e.Ratio
			if ratio < 1 {
				ratio = 1
			}
			for i := 0; i < ratio; i++ {
				pool = append(pool, poolItem{e.Font, e.FontSize})
			}
		}
		if len(pool) > 0 {
			chosen := pool[rng.ChoiceInt(len(pool))]
			fd, sizeOverride = chosen.fd, chosen.size
		}
	}
	var adj *CharAdjustment
	if p.CharAdjustments != nil {
		adj = p.CharAdjustments[string(r)]
	}
	if adj != nil {
		if override := p.fontForAdjustment(adj); override != nil {
			fd = override
		}
		if adj.FontSize > 0 {
			sizeOverride = adj.FontSize
		}
	}
	effSize := sizeOverride
	if effSize <= 0 {
		effSize = p.Rules.FontSize
	}
	if p.CharSizes != nil {
		if sz, ok := p.CharSizes[globalOffset]; ok && sz > 0 {
			effSize = sz
		}
	}
	baseSize := effSize
	if rule, ok := p.punctRule(r); ok {
		effSize = baseSize * rule.Scale
	}
	m := CharMetrics{
		char: r, fontData: fd, effectiveFontSize: effSize, baseFontSize: baseSize,
		charWidth: p.charAdvanceMM(r, fd, baseSize),
		charSpacing: p.charSpacing(r, rng),
		charType: "char", fontSizeOverride: sizeOverride, adjust: adj,
	}
	if p.Rules.VerticalOffsetMax > 0 {
		mag := rng.Uniform(p.Rules.VerticalOffsetMin, p.Rules.VerticalOffsetMax)
		sign := rng.Sign()
		if p.Rules.SmartOffsetEnabled && lineIdx%2 == 0 {
			sign = 1
		}
		m.yOffset = mag * sign
	}
	if p.Rules.TiltAngleMin != 0 || p.Rules.TiltAngleMax != 0 {
		m.tiltAngle = rng.Uniform(p.Rules.TiltAngleMin, p.Rules.TiltAngleMax)
	}
	return m
}

func (p *Pipeline) transformOne(m CharMetrics, x, centerY float64) ([]Segment, [4]float64, bool) {
	if m.charType != "char" || m.fontData == nil {
		return nil, [4]float64{}, false
	}
	g := m.fontData.Glyph(m.char)
	if len(g.X) == 0 {
		return nil, [4]float64{}, false
	}
	em := m.fontData.EmSize
	if em <= 0 {
		em = 1000.0
	}
	// The active Python pipeline (both C batch and fallback) ignores scale_x/scale_y;
	// only offset_x/offset_y/rotation participate in layout. Keep that exact behaviour.
	scale := m.effectiveFontSize / em
	rot := m.tiltAngle
	offX, offY := 0.0, 0.0
	if m.adjust != nil {
		offX, offY = m.adjust.OffsetX, m.adjust.OffsetY
		if m.adjust.Rotation != 0 {
			rot = m.adjust.Rotation
		}
	}
	minGX, maxGX, maxGY, minGY := math.Inf(1), math.Inf(-1), math.Inf(-1), math.Inf(1)
	for i, px := range g.X {
		if px < minGX {
			minGX = px
		}
		if px > maxGX {
			maxGX = px
		}
		if g.Y[i] < minGY {
			minGY = g.Y[i]
		}
		if g.Y[i] > maxGY {
			maxGY = g.Y[i]
		}
	}
	charCenterY := (minGY + maxGY) / 2.0
	n := len(g.X)
	tx := make([]float64, n)
	ty := make([]float64, n)
	cellOffset := 0.0
	if p.Rules != nil && p.Rules.IsGridMode && p.Rules.ColSpacing > 0 {
		cellOffset = (p.Rules.ColSpacing - (maxGX-minGX)*scale) / 2.0
	}
	for i := 0; i < n; i++ {
		tx[i] = x + cellOffset + (g.X[i]-minGX)*scale + offX
		ty[i] = (centerY + m.yOffset) + (g.Y[i]-charCenterY)*scale + offY
	}
	if rot != 0 {
		cx, cy := 0.0, 0.0
		for i := 0; i < n; i++ {
			cx += tx[i]
			cy += ty[i]
		}
		cx /= float64(n)
		cy /= float64(n)
		rad := rot * math.Pi / 180.0
		ca, sa := math.Cos(rad), math.Sin(rad)
		for i := 0; i < n; i++ {
			dx, dy := tx[i]-cx, ty[i]-cy
			tx[i] = cx + dx*ca - dy*sa
			ty[i] = cy + dx*sa + dy*ca
		}
	}
	var segs []Segment
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	hasCur := false
	var curX, curY float64
	for i, t := range g.Types {
		switch t {
		case PathMoveTo:
			curX, curY, hasCur = tx[i], ty[i], true
		case PathLineTo:
			if hasCur {
				segs = append(segs, Segment{X1: curX, Y1: curY, X2: tx[i], Y2: ty[i], Draw: 1})
				curX, curY = tx[i], ty[i]
			}
		}
	}
	if len(segs) == 0 {
		return nil, [4]float64{}, false
	}
	for _, s := range segs {
		for _, pair := range [][2]float64{{s.X1, s.Y1}, {s.X2, s.Y2}} {
			if pair[0] < minX { minX = pair[0] }
			if pair[0] > maxX { maxX = pair[0] }
			if pair[1] < minY { minY = pair[1] }
			if pair[1] > maxY { maxY = pair[1] }
		}
	}
	return segs, [4]float64{minX, minY, maxX, maxY}, true
}

func (p *Pipeline) assemble(m CharMetrics, x, centerY float64, charIndex, lineIdx, pageIdx int,
	segs []Segment, bbox [4]float64, hasBBox bool) ProcessedChar {
	pc := ProcessedChar{
		Char: string(m.char), CharIndex: charIndex, X: x, Y: centerY + m.yOffset,
		LineIdx: lineIdx, PageIdx: pageIdx,
		EffectiveFontSize: m.effectiveFontSize, CharWidth: m.charWidth,
		CharSpacing: m.charSpacing, VerticalOffset: m.yOffset, TiltAngle: m.tiltAngle,
		Segments: segs, HasBBox: hasBBox, CharType: m.charType,
		FontSizeOverride: m.fontSizeOverride,
	}
	if hasBBox {
		pc.BBox = bbox
	}
	if m.fontData != nil {
		pc.FontName = m.fontData.Name
	}
	return pc
}

// ComputePositions performs full-document layout into global multi-page mm.
// Each line uses an independent seed, so full and incremental reflow agree.
func (p *Pipeline) ComputePositions(text string) []ProcessedChar {
	if p.Rules == nil || p.Font == nil || text == "" {
		return nil
	}
	r := p.Rules
	linesPerPage := r.LinesPerPage
	if linesPerPage == 0 {
		linesPerPage = len(r.RowDefs)
	}
	if linesPerPage == 0 {
		linesPerPage = 1
	}
	result := make([]ProcessedChar, 0, len(text))
	charIndex := 0
	// Python re.split(r'[\r\n]', text) semantics (keeps empty lines).
	lines := splitNewlines(text)
	for lineIdx, lineText := range lines {
		if lineIdx >= len(r.RowDefs) {
			break
		}
		if lineIdx > 0 {
			charIndex++
		}
		row := r.RowDefs[lineIdx]
		centerY := (row[0] + row[1]) / 2.0
		pageIdx := lineIdx / linesPerPage
		rng := pymath.NewRand(int64(lineIdx*10000 + p.RefreshSeed*10000))
		var metrics []CharMetrics
		var offs []int
		lineWidth := 0.0
		for byteIdx, ch := range lineText {
			off := charIndex + utf8.RuneCountInString(lineText[:byteIdx])
			m := p.resolveChar(ch, rng, lineIdx, off)
			metrics = append(metrics, m)
			offs = append(offs, off)
			lineWidth += m.charWidth + m.charSpacing
		}
		// Distributed alignment: spread selected characters evenly across the row.
		if len(metrics) >= 2 && len(p.DistributeRanges) > 0 {
			for _, dr := range p.DistributeRanges {
				i0, i1 := -1, -1
				for i, off := range offs {
					if off >= dr[0] && off < dr[1] {
						if i0 < 0 { i0 = i }
						i1 = i
					}
				}
				if i0 < 0 || i1 <= i0 { continue }
				// Punctuation rules take precedence over home "selected align":
				// spread only normal chars; punctuation keeps its own spacing.
				idx := make([]int, 0, i1-i0+1)
				for k := i0; k <= i1; k++ {
					if _, isPunct := p.punctRule(metrics[k].char); !isPunct {
						idx = append(idx, k)
					}
				}
				if len(idx) < 2 { continue }
				sum := 0.0
				for j, k := range idx {
					sum += metrics[k].charWidth
					if j > 0 { sum += metrics[k].charSpacing }
				}
				extra := (row[3]-row[2] - sum) / float64(len(idx)-1)
				if extra < 0 { extra = 0 }
				for _, k := range idx[:len(idx)-1] {
					metrics[k].charSpacing += extra
				}
			}
		}
		lineWidth = 0
		for _, m := range metrics { lineWidth += m.charWidth + m.charSpacing }
		x := row[2] + p.lineOffset(lineIdx, lineWidth, row[3]-row[2])
		rowH := row[1] - row[0]
		for i, m := range metrics {
			cy := centerY
			var segs []Segment
			var bbox [4]float64
			var hasBBox bool
			if rule, isPunct := p.punctRule(m.char); isPunct {
				// Punctuation scale + vertical alignment wins over the home
				// page's per-character alignment controls in every layout.
				switch rule.Alignment {
				case 1: // vertical center
					cy = (row[0] + row[1]) / 2
				case 2: // top
					cy = row[0] + m.baseFontSize/2
				default: // bottom
					cy = row[1] - m.baseFontSize/2
				}
				segs, bbox, hasBBox = p.transformOne(m, x, cy)
			} else {
				segs, bbox, hasBBox = p.transformOne(m, x, centerY)
				if va, ok := p.CharVAligns[offs[i]]; ok && hasBBox {
					pad := rowH * 0.06
					var shift float64
					switch va {
					case 0: // bottom: glyph ink bottom near row bottom
						shift = (row[1] - pad) - bbox[3]
					case 1: // center: glyph ink centered in row
						shift = centerY - (bbox[1]+bbox[3])/2
					case 2: // top: glyph ink top near row top
						shift = (row[0] + pad) - bbox[1]
					}
					if math.Abs(shift) > 1e-6 {
						cy = centerY + shift
						segs, bbox, hasBBox = p.transformOne(m, x, cy)
					}
				}
			}
			result = append(result, p.assemble(m, x, cy, charIndex, lineIdx, pageIdx, segs, bbox, hasBBox))
			x += m.charWidth + m.charSpacing
			charIndex++
		}
	}
	p.lastChars = result
	return result
}

func splitNewlines(s string) []string {
	out := []string{}
	start := 0
	for i, r := range s {
		if r == '\r' || r == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	out = append(out, s[start:])
	return out
}

// ComputeLineBreaks wraps text to availableWidth using the same per-line RNG as ComputePositions.
func (p *Pipeline) ComputeLineBreaks(text string, availWidth, firstLineIndent float64, lineIdx int) []string {
	if text == "" {
		return []string{text}
	}
	var parts []string
	pos := 0
	n := len(text)
	lineNo := lineIdx
	isFirst := true
	for pos < n {
		ch := rune(text[pos])
		if ch == '\r' || ch == '\n' {
			parts = append(parts, "")
			pos++
			lineNo++
			isFirst = true
			continue
		}
		rng := pymath.NewRand(int64(lineNo*10000 + p.RefreshSeed*10000))
		indent := 0.0
		if isFirst {
			indent = firstLineIndent
		}
		start := pos
		curX := 0.0
		for pos < n {
			r, size := decodeRuneAt(text, pos)
			if r == '\r' || r == '\n' {
				break
			}
			m := p.resolveChar(r, rng, lineNo, utf8.RuneCountInString(text[:pos]))
			advance := m.charWidth + m.charSpacing
			if pos > start && curX+advance+indent > availWidth {
				break
			}
			curX += advance
			pos += size
		}
		parts = append(parts, text[start:pos])
		lineNo++
		isFirst = false
	}
	if len(parts) == 0 {
		return []string{text}
	}
	return parts
}

func decodeRuneAt(s string, i int) (rune, int) {
	for _, r := range s[i:] {
		return r, len(string(r))
	}
	return 0, 1
}

// GetRenderData returns processable characters filtered by page.
func (p *Pipeline) GetRenderData(pageIdx *int) []ProcessedChar {
	if pageIdx == nil {
		return append([]ProcessedChar(nil), p.lastChars...)
	}
	var out []ProcessedChar
	for _, pc := range p.lastChars {
		if pc.PageIdx == *pageIdx {
			out = append(out, pc)
		}
	}
	return out
}

// GetMachineData returns page-normalised, axis-mapped coordinates.
// Passing pageIdx normalises y back to the paper frame before axis mapping.
func (p *Pipeline) GetMachineData(pageIdx *int) []ProcessedChar {
	data := p.GetRenderData(pageIdx)
	if pageIdx != nil && p.Rules != nil {
		pageH := p.Rules.PageHeight
		if pageH > 0 {
			dy := float64(*pageIdx) * (pageH + p.Rules.PageGap)
			if dy != 0 {
				data = append([]ProcessedChar(nil), data...)
				for i := range data {
					data[i].Y -= dy
					for j := range data[i].Segments {
						data[i].Segments[j].Y1 -= dy
						data[i].Segments[j].Y2 -= dy
					}
					if data[i].HasBBox {
						data[i].BBox[1] -= dy
						data[i].BBox[3] -= dy
					}
				}
			}
		}
	}
	if !p.HasAxis {
		return data
	}
	for i := range data {
		data[i].X, data[i].Y = MapPoint(data[i].X, data[i].Y, p.Axis)
		for j := range data[i].Segments {
			s := &data[i].Segments[j]
			s.X1, s.Y1 = MapPoint(s.X1, s.Y1, p.Axis)
			s.X2, s.Y2 = MapPoint(s.X2, s.Y2, p.Axis)
		}
		if data[i].HasBBox {
			x1, y1 := MapPoint(data[i].BBox[0], data[i].BBox[1], p.Axis)
			x2, y2 := MapPoint(data[i].BBox[2], data[i].BBox[3], p.Axis)
			data[i].BBox = [4]float64{math.Min(x1, x2), math.Min(y1, y2), math.Max(x1, x2), math.Max(y1, y2)}
		}
	}
	return data
}

// LastChars returns the most recent layout result.
func (p *Pipeline) LastChars() []ProcessedChar { return p.lastChars }

// lastChars caches the most recent ComputePositions output.
var _ = 0
