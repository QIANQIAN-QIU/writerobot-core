package engine

import (
	"sort"

	"github.com/QIANQIAN-QIU/writerobot-core/engine/uuid"
)

// RowDef is one writing row in paper/global coordinates:
// (y_top, y_bottom, x_start, x_end) in mm.
// Python packs these as 4-tuples; the layout engine only reads index 0..3.
type RowDef = [4]float64

// CustomLine is a user-drawn template line stored in paper-absolute mm.
type CustomLine struct {
	LineID      string  `json:"line_id"`
	LineType    string  `json:"line_type"` // horizontal / vertical
	Writable    bool    `json:"writable"`
	StartX      float64 `json:"start_x"`
	StartY      float64 `json:"start_y"`
	EndX        float64 `json:"end_x"`
	EndY        float64 `json:"end_y"`
	IsUserDrawn bool    `json:"is_user_drawn"`
	Style       string  `json:"style"`
}

// CustomLinesFromRaw decodes custom_lines_data, skipping the embedded _table_data marker.
func CustomLinesFromRaw(raw []map[string]interface{}) []CustomLine {
	out := make([]CustomLine, 0, len(raw))
	for _, m := range raw {
		if _, ok := m["_table_data"]; ok {
			continue
		}
		cl := CustomLine{
			LineID:      strVal(m["line_id"]),
			LineType:    strVal(m["line_type"]),
			Writable:    boolVal(m["writable"]),
			StartX:      numVal(m["start_x"]),
			StartY:      numVal(m["start_y"]),
			EndX:        numVal(m["end_x"]),
			EndY:        numVal(m["end_y"]),
			IsUserDrawn: boolValDefault(m["is_user_drawn"], true),
			Style:       strValDefault(m["style"], "solid"),
		}
		if cl.LineID == "" {
			cl.LineID = uuid.New()
		}
		if cl.Style == "" {
			cl.Style = "solid"
		}
		out = append(out, cl)
	}
	return out
}

// CustomLinesToRaw converts typed custom lines back into JSON-friendly maps.
func CustomLinesToRaw(lines []CustomLine) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(lines))
	for _, cl := range lines {
		if cl.LineID == "" {
			cl.LineID = uuid.New()
		}
		if cl.Style == "" {
			cl.Style = "solid"
		}
		out = append(out, map[string]interface{}{
			"line_id": cl.LineID, "line_type": cl.LineType, "writable": cl.Writable,
			"start_x": cl.StartX, "start_y": cl.StartY, "end_x": cl.EndX, "end_y": cl.EndY,
			"is_user_drawn": cl.IsUserDrawn, "style": cl.Style,
		})
	}
	return out
}

func strVal(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func strValDefault(v interface{}, def string) string {
	if s, ok := v.(string); ok && s != "" {
		return s
	}
	return def
}

func numVal(v interface{}) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int64:
		return float64(n)
	}
	return 0
}

func boolVal(v interface{}) bool {
	switch b := v.(type) {
	case bool:
		return b
	case float64:
		return b != 0
	case int:
		return b != 0
	}
	return false
}

func boolValDefault(v interface{}, def bool) bool {
	if v == nil {
		return def
	}
	return boolVal(v)
}

// CustomLinesToTemplateLines mirrors custom_template.bridge.custom_lines_to_template_lines.
// It keeps every writable horizontal line plus the first non-writable horizontal line
// (the top frame, which defines the first row's upper edge), sorted by y.
func CustomLinesToTemplateLines(lines []CustomLine) []TemplateLine {
	var result []TemplateLine
	var firstFrame *TemplateLine
	for _, cl := range lines {
		if cl.LineType != "horizontal" {
			continue
		}
		tl := TemplateLine{Y: cl.StartY, XStart: cl.StartX, XEnd: cl.EndX, LineType: cl.Style}
		if tl.LineType == "" {
			tl.LineType = "solid"
		}
		if cl.Writable {
			result = append(result, tl)
		} else if firstFrame == nil {
			cp := tl
			firstFrame = &cp
		}
	}
	if firstFrame != nil {
		result = append([]TemplateLine{*firstFrame}, result...)
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Y < result[j].Y })
	return result
}

// CustomVertical is a vertical separator used to split horizontal rows into cells.
type CustomVertical struct {
	X       float64
	YTop    float64
	YBottom float64
}

// CustomLinesToVerticals mirrors custom_lines_to_verticals.
func CustomLinesToVerticals(lines []CustomLine) []CustomVertical {
	var out []CustomVertical
	for _, cl := range lines {
		if cl.LineType != "vertical" {
			continue
		}
		// Python: cl.get("writable", True) — a missing writable defaults to true,
		// but our decoder defaults false; only explicit non-writable lines split rows.
		if cl.Writable {
			continue
		}
		top, bottom := cl.StartY, cl.EndY
		if top > bottom {
			top, bottom = bottom, top
		}
		out = append(out, CustomVertical{X: cl.StartX, YTop: top, YBottom: bottom})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].X < out[j].X })
	return out
}

// ComputeCustomRowDefs mirrors custom_template.bridge.compute_custom_row_defs.
// Each pair of adjacent horizontal lines forms a row; vertical lines crossing the
// full row height split it into cells. Segments narrower than 0.1mm are discarded.
func ComputeCustomRowDefs(hLines []TemplateLine, vLines []CustomVertical) []RowDef {
	if len(hLines) < 2 {
		return nil
	}
	var rows []RowDef
	for i := 0; i < len(hLines)-1; i++ {
		yTop := hLines[i].Y
		yBottom := hLines[i+1].Y
		xStart := hLines[i].XStart
		xEnd := hLines[i].XEnd
		var splitX []float64
		for _, v := range vLines {
			if xStart < v.X && v.X < xEnd && v.YTop <= yTop && v.YBottom >= yBottom {
				splitX = append(splitX, v.X)
			}
		}
		if len(splitX) == 0 {
			rows = append(rows, RowDef{yTop, yBottom, xStart, xEnd})
			continue
		}
		sort.Float64s(splitX)
		segs := append([]float64{xStart}, splitX...)
		segs = append(segs, xEnd)
		for j := 0; j < len(segs)-1; j++ {
			if segs[j+1]-segs[j] > 0.1 {
				rows = append(rows, RowDef{yTop, yBottom, segs[j], segs[j+1]})
			}
		}
	}
	return rows
}

// BuildRowDefs is the single source of truth for turning a template into rows.
// It mirrors LayoutService._build_row_defs plus the custom-template branch in
// NotebookEditor._rebuild_row_defs:
//   - custom lines: adjacent horizontal lines, split by vertical separators;
//   - >=2 horizontal lines: rows BETWEEN consecutive lines;
//   - 1 line: a single row ending at that line;
//   - 0 lines: implicit rows at font_size*1.2 until the bottom margin.
func BuildRowDefs(tmpl *PaperTemplate, fontSize float64) []RowDef {
	if tmpl == nil {
		return nil
	}
	if tmpl.TemplateType == "custom" {
		raw := tmpl.CustomLinesData
		if len(raw) == 0 && tmpl.TableData != nil {
			if td, ok := TableDataFromMap(tmpl.TableData); ok {
				raw = TableToCustomLines(td)
			}
		}
		if len(raw) > 0 {
			h := CustomLinesToTemplateLines(CustomLinesFromRaw(raw))
			v := CustomLinesToVerticals(CustomLinesFromRaw(raw))
			return ComputeCustomRowDefs(h, v)
		}
		return nil
	}
	var hLines []TemplateLine
	for _, l := range tmpl.Lines {
		if l.LineType == "solid" || l.LineType == "dashed" || l.LineType == "dotted" || l.LineType == "" {
			hLines = append(hLines, l)
		}
	}
	sort.SliceStable(hLines, func(i, j int) bool { return hLines[i].Y < hLines[j].Y })
	var single []RowDef
	switch {
	case len(hLines) >= 2:
		for i := 0; i < len(hLines)-1; i++ {
			single = append(single, RowDef{hLines[i].Y, hLines[i+1].Y, hLines[i].XStart, hLines[i].XEnd})
		}
	case len(hLines) == 1:
		single = append(single, RowDef{hLines[0].Y - fontSize, hLines[0].Y, hLines[0].XStart, hLines[0].XEnd})
	default:
		ls := fontSize * 1.2
		for y := tmpl.MarginTop; y+ls <= tmpl.PaperHeight-tmpl.MarginBottom; y += ls {
			single = append(single, RowDef{y, y + ls, tmpl.MarginLeft, tmpl.PaperWidth - tmpl.MarginRight})
		}
	}
	return single
}

// BuildMultiPageRowDefs repeats single-page rows for every page, offsetting y by
// page_idx * (paper_height + 10mm) — the global multi-page coordinate contract.
func BuildMultiPageRowDefs(single []RowDef, pageCount int, paperHeight, pageGap float64) []RowDef {
	if pageCount < 1 {
		pageCount = 1
	}
	if pageGap == 0 {
		pageGap = 10.0
	}
	step := paperHeight + pageGap
	all := make([]RowDef, 0, len(single)*pageCount)
	for pg := 0; pg < pageCount; pg++ {
		off := float64(pg) * step
		for _, r := range single {
			all = append(all, RowDef{r[0] + off, r[1] + off, r[2], r[3]})
		}
	}
	return all
}

// FirstRowCount returns how many rows one page holds for this template.
func (t PaperTemplate) SinglePageRowCount(fontSize float64) int {
	return len(BuildRowDefs(&t, fontSize))
}
