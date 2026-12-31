package engine

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/QIANQIAN-QIU/writerobot-core/engine/uuid"
)

// TableCell describes a merged cell region.
type TableCell struct {
	Row     int `json:"row"`
	Col     int `json:"col"`
	RowSpan int `json:"row_span"`
	ColSpan int `json:"col_span"`
}

// TableTemplateData mirrors models.table_template.TableTemplateData.
type TableTemplateData struct {
	Rows           []float64      `json:"rows"`
	Cols           []float64      `json:"cols"`
	MarginTop      float64        `json:"margin_top"`
	MarginLeft     float64        `json:"margin_left"`
	MergedCells    []TableCell    `json:"merged_cells"`
	CellAlignments map[string]int `json:"cell_alignments"`
}

// DefaultTableTemplateData mirrors TableTemplateData() defaults.
func DefaultTableTemplateData() *TableTemplateData {
	rows := make([]float64, 25)
	for i := range rows {
		rows[i] = 10.0
	}
	cols := make([]float64, 3)
	for i := range cols {
		cols[i] = 53.3
	}
	return &TableTemplateData{
		Rows: rows, Cols: cols, MarginTop: 20.0, MarginLeft: 25.0,
		MergedCells: []TableCell{}, CellAlignments: map[string]int{},
	}
}

func (t *TableTemplateData) RowCount() int { return len(t.Rows) }
func (t *TableTemplateData) ColCount() int { return len(t.Cols) }

func (t *TableTemplateData) TotalHeight() float64 {
	s := 0.0
	for _, v := range t.Rows {
		s += v
	}
	return s
}

func (t *TableTemplateData) TotalWidth() float64 {
	s := 0.0
	for _, v := range t.Cols {
		s += v
	}
	return s
}

func sumFirst(a []float64, n int) float64 {
	if n > len(a) {
		n = len(a)
	}
	s := 0.0
	for i := 0; i < n; i++ {
		s += a[i]
	}
	return s
}

// GetCellRectMM returns (x_start, y_start, x_end, y_end) in paper mm.
func (t *TableTemplateData) GetCellRectMM(row, col int) (float64, float64, float64, float64) {
	xs := t.MarginLeft + sumFirst(t.Cols, col)
	ys := t.MarginTop + sumFirst(t.Rows, row)
	return xs, ys, xs + t.Cols[col], ys + t.Rows[row]
}

// GetMergedCell returns the merged region containing (row, col), if any.
func (t *TableTemplateData) GetMergedCell(row, col int) *TableCell {
	for i := range t.MergedCells {
		mc := &t.MergedCells[i]
		if mc.Row <= row && row < mc.Row+mc.RowSpan && mc.Col <= col && col < mc.Col+mc.ColSpan {
			return mc
		}
	}
	return nil
}

// IsCellHidden reports whether (row, col) is swallowed by a merge (not its top-left anchor).
func (t *TableTemplateData) IsCellHidden(row, col int) bool {
	mc := t.GetMergedCell(row, col)
	if mc == nil {
		return false
	}
	return !(mc.Row == row && mc.Col == col)
}

// CanMerge checks whether the region can be merged without overlapping another merge.
func (t *TableTemplateData) CanMerge(row, col, rowSpan, colSpan int) bool {
	if row < 0 || col < 0 || row+rowSpan > t.RowCount() || col+colSpan > t.ColCount() {
		return false
	}
	for r := row; r < row+rowSpan; r++ {
		for c := col; c < col+colSpan; c++ {
			ex := t.GetMergedCell(r, c)
			if ex != nil && !(ex.Row == row && ex.Col == col && ex.RowSpan == rowSpan && ex.ColSpan == colSpan) {
				return false
			}
		}
	}
	return true
}

// MergeCells merges the given region, replacing overlapping merges first.
func (t *TableTemplateData) MergeCells(row, col, rowSpan, colSpan int) {
	kept := make([]TableCell, 0, len(t.MergedCells))
	for _, mc := range t.MergedCells {
		overlap := mc.Row >= row && mc.Row < row+rowSpan && mc.Col >= col && mc.Col < col+colSpan
		if !overlap {
			kept = append(kept, mc)
		}
	}
	t.MergedCells = append(kept, TableCell{row, col, rowSpan, colSpan})
}

// UnmergeCells removes the merge containing (row, col).
func (t *TableTemplateData) UnmergeCells(row, col int) {
	mc := t.GetMergedCell(row, col)
	if mc == nil {
		return
	}
	target := *mc
	kept := make([]TableCell, 0, len(t.MergedCells))
	for _, m := range t.MergedCells {
		if m != target {
			kept = append(kept, m)
		}
	}
	t.MergedCells = kept
}

// GetCellAlignment returns 0=left, 1=center, 2=right.
func (t *TableTemplateData) GetCellAlignment(row, col int) int {
	if t.CellAlignments == nil {
		return 0
	}
	return t.CellAlignments[fmt.Sprintf("%d,%d", row, col)]
}

// SetCellAlignment sets alignment for a cell (0 removes the entry).
func (t *TableTemplateData) SetCellAlignment(row, col, align int) {
	if t.CellAlignments == nil {
		t.CellAlignments = map[string]int{}
	}
	key := fmt.Sprintf("%d,%d", row, col)
	if align == 0 {
		delete(t.CellAlignments, key)
	} else {
		t.CellAlignments[key] = align
	}
}

// SetRangeAlignment sets alignment for an inclusive rectangular range.
func (t *TableTemplateData) SetRangeAlignment(r0, c0, r1, c1, align int) {
	for r := r0; r <= r1; r++ {
		for c := c0; c <= c1; c++ {
			t.SetCellAlignment(r, c, align)
		}
	}
}

// AddRowAfter inserts a row after row, duplicating its height, and updates merges.
func (t *TableTemplateData) AddRowAfter(row int) {
	h := 10.0
	if row >= 0 && row < len(t.Rows) {
		h = t.Rows[row]
	}
	idx := row + 1
	if idx < 0 {
		idx = 0
	}
	if idx > len(t.Rows) {
		idx = len(t.Rows)
	}
	t.Rows = append(t.Rows, 0)
	copy(t.Rows[idx+1:], t.Rows[idx:])
	t.Rows[idx] = h
	for i := range t.MergedCells {
		mc := &t.MergedCells[i]
		if mc.Row > row {
			mc.Row++
		} else if mc.Row <= row && row < mc.Row+mc.RowSpan {
			mc.RowSpan++
		}
	}
	t.rekeyAlignments()
}

// AddColAfter inserts a column after col, duplicating its width, and updates merges.
func (t *TableTemplateData) AddColAfter(col int) {
	w := 40.0
	if col >= 0 && col < len(t.Cols) {
		w = t.Cols[col]
	}
	idx := col + 1
	if idx < 0 {
		idx = 0
	}
	if idx > len(t.Cols) {
		idx = len(t.Cols)
	}
	t.Cols = append(t.Cols, 0)
	copy(t.Cols[idx+1:], t.Cols[idx:])
	t.Cols[idx] = w
	for i := range t.MergedCells {
		mc := &t.MergedCells[i]
		if mc.Col > col {
			mc.Col++
		} else if mc.Col <= col && col < mc.Col+mc.ColSpan {
			mc.ColSpan++
		}
	}
	t.rekeyAlignments()
}

// DeleteRow removes a row (keeps at least one) and drops spans crossing it.
func (t *TableTemplateData) DeleteRow(row int) {
	if len(t.Rows) <= 1 || row < 0 || row >= len(t.Rows) {
		return
	}
	var kept []TableCell
	for _, mc := range t.MergedCells {
		if mc.Row <= row && row < mc.Row+mc.RowSpan {
			continue
		}
		if mc.Row > row {
			mc.Row--
		}
		kept = append(kept, mc)
	}
	t.MergedCells = kept
	t.Rows = append(t.Rows[:row], t.Rows[row+1:]...)
	t.rekeyAlignments()
}

// DeleteCol removes a column (keeps at least one) and drops spans crossing it.
func (t *TableTemplateData) DeleteCol(col int) {
	if len(t.Cols) <= 1 || col < 0 || col >= len(t.Cols) {
		return
	}
	var kept []TableCell
	for _, mc := range t.MergedCells {
		if mc.Col <= col && col < mc.Col+mc.ColSpan {
			continue
		}
		if mc.Col > col {
			mc.Col--
		}
		kept = append(kept, mc)
	}
	t.MergedCells = kept
	t.Cols = append(t.Cols[:col], t.Cols[col+1:]...)
	t.rekeyAlignments()
}

func (t *TableTemplateData) rekeyAlignments() {
	// Keep alignment keys as-is: Python does not shift cell_alignments on row/col ops.
	_ = t.CellAlignments
}

// ToMap serializes to the Python dict layout (for templates.table_data / _table_data).
func (t *TableTemplateData) ToMap() map[string]interface{} {
	merged := make([]map[string]interface{}, 0, len(t.MergedCells))
	for _, mc := range t.MergedCells {
		merged = append(merged, map[string]interface{}{
			"row": mc.Row, "col": mc.Col, "row_span": mc.RowSpan, "col_span": mc.ColSpan,
		})
	}
	aligns := map[string]interface{}{}
	for k, v := range t.CellAlignments {
		aligns[k] = v
	}
	rows := make([]interface{}, len(t.Rows))
	for i, v := range t.Rows {
		rows[i] = v
	}
	cols := make([]interface{}, len(t.Cols))
	for i, v := range t.Cols {
		cols[i] = v
	}
	return map[string]interface{}{
		"rows": rows, "cols": cols, "margin_top": t.MarginTop, "margin_left": t.MarginLeft,
		"merged_cells": merged, "cell_alignments": aligns,
	}
}

// TableDataFromMap parses the Python dict layout.
func TableDataFromMap(m map[string]interface{}) (*TableTemplateData, bool) {
	if m == nil {
		return nil, false
	}
	d := DefaultTableTemplateData()
	d.Rows = nil
	if arr, ok := m["rows"].([]interface{}); ok {
		for _, v := range arr {
			d.Rows = append(d.Rows, numVal(v))
		}
	}
	if len(d.Rows) == 0 {
		d.Rows = make([]float64, 25)
		for i := range d.Rows {
			d.Rows[i] = 10.0
		}
	}
	d.Cols = nil
	if arr, ok := m["cols"].([]interface{}); ok {
		for _, v := range arr {
			d.Cols = append(d.Cols, numVal(v))
		}
	}
	if len(d.Cols) == 0 {
		d.Cols = []float64{53.3, 53.3, 53.3}
	}
	if v, ok := m["margin_top"]; ok {
		d.MarginTop = numVal(v)
	}
	if v, ok := m["margin_left"]; ok {
		d.MarginLeft = numVal(v)
	}
	if arr, ok := m["merged_cells"].([]interface{}); ok {
		for _, it := range arr {
			mc, ok := it.(map[string]interface{})
			if !ok {
				continue
			}
			cell := TableCell{Row: int(numVal(mc["row"])), Col: int(numVal(mc["col"])), RowSpan: 1, ColSpan: 1}
			if v, ok := mc["row_span"]; ok {
				cell.RowSpan = int(numVal(v))
			}
			if v, ok := mc["col_span"]; ok {
				cell.ColSpan = int(numVal(v))
			}
			d.MergedCells = append(d.MergedCells, cell)
		}
	}
	if am, ok := m["cell_alignments"].(map[string]interface{}); ok {
		for k, v := range am {
			parts := strings.Split(k, ",")
			if len(parts) == 2 {
				r, e1 := strconv.Atoi(strings.TrimSpace(parts[0]))
				c, e2 := strconv.Atoi(strings.TrimSpace(parts[1]))
				if e1 == nil && e2 == nil {
					d.CellAlignments[fmt.Sprintf("%d,%d", r, c)] = int(numVal(v))
				}
			}
		}
	}
	return d, true
}

// TableDataFromCustomLines extracts _table_data from custom_lines_data.
func TableDataFromCustomLines(raw []map[string]interface{}) (*TableTemplateData, bool) {
	for _, m := range raw {
		if td, ok := m["_table_data"].(map[string]interface{}); ok {
			return TableDataFromMap(td)
		}
	}
	return nil, false
}

// IsTableTemplate reports whether custom_lines_data carries a _table_data marker.
func IsTableTemplate(raw []map[string]interface{}) bool {
	for _, m := range raw {
		if _, ok := m["_table_data"]; ok {
			return true
		}
	}
	return false
}

// TableToCustomLines mirrors bridge.table_to_custom_lines.
// Top frame is non-writable; each row's bottom line is writable and split around
// merged regions; vertical lines split around merged regions. The trailing entry is
// {"_table_data": ...} for backward compatibility.
func TableToCustomLines(t *TableTemplateData) []map[string]interface{} {
	var lines []map[string]interface{}
	mx, my := t.MarginLeft, t.MarginTop
	totalW, totalH := t.TotalWidth(), t.TotalHeight()
	hline := func(x1, y, x2 float64, writable bool) map[string]interface{} {
		return map[string]interface{}{
			"line_id": uuid.New(), "line_type": "horizontal", "writable": writable,
			"start_x": x1, "start_y": y, "end_x": x2, "end_y": y,
			"is_user_drawn": true, "style": "solid",
		}
	}
	vline := func(x, y1, y2 float64) map[string]interface{} {
		return map[string]interface{}{
			"line_id": uuid.New(), "line_type": "vertical", "writable": false,
			"start_x": x, "start_y": y1, "end_x": x, "end_y": y2,
			"is_user_drawn": true, "style": "solid",
		}
	}
	lines = append(lines, hline(mx, my, mx+totalW, false))
	y := my
	for i := 0; i < t.RowCount(); i++ {
		y += t.Rows[i]
		for _, seg := range hlineSegments(t, i, mx, mx+totalW) {
			lines = append(lines, hline(seg[0], y, seg[1], true))
		}
	}
	lines = append(lines, vline(mx, my, my+totalH))
	x := mx
	for j := 0; j < t.ColCount(); j++ {
		x += t.Cols[j]
		if j < t.ColCount()-1 {
			for _, seg := range vlineSegments(t, j+1, my, my+totalH) {
				lines = append(lines, vline(x, seg[0], seg[1]))
			}
		}
	}
	lines = append(lines, vline(mx+totalW, my, my+totalH))
	lines = append(lines, map[string]interface{}{"_table_data": t.ToMap()})
	return lines
}

type hideSpan struct{ a, b float64 }

func hlineSegments(t *TableTemplateData, rowIdx int, xStart, xEnd float64) [][2]float64 {
	yLine := t.MarginTop + sumFirst(t.Rows, rowIdx+1)
	var hidden []hideSpan
	for _, mc := range t.MergedCells {
		top := t.MarginTop + sumFirst(t.Rows, mc.Row)
		bottom := t.MarginTop + sumFirst(t.Rows, mc.Row+mc.RowSpan)
		if top < yLine && yLine < bottom {
			hs := t.MarginLeft + sumFirst(t.Cols, mc.Col)
			he := t.MarginLeft + sumFirst(t.Cols, mc.Col+mc.ColSpan)
			hidden = append(hidden, hideSpan{hs, he})
		}
	}
	return cutSegments(hidden, xStart, xEnd)
}

func vlineSegments(t *TableTemplateData, colIdx int, yStart, yEnd float64) [][2]float64 {
	xLine := t.MarginLeft + sumFirst(t.Cols, colIdx)
	var hidden []hideSpan
	for _, mc := range t.MergedCells {
		left := t.MarginLeft + sumFirst(t.Cols, mc.Col)
		right := t.MarginLeft + sumFirst(t.Cols, mc.Col+mc.ColSpan)
		if left < xLine && xLine < right {
			hs := t.MarginTop + sumFirst(t.Rows, mc.Row)
			he := t.MarginTop + sumFirst(t.Rows, mc.Row+mc.RowSpan)
			hidden = append(hidden, hideSpan{hs, he})
		}
	}
	return cutSegments(hidden, yStart, yEnd)
}

func cutSegments(hidden []hideSpan, start, end float64) [][2]float64 {
	if len(hidden) == 0 {
		return [][2]float64{{start, end}}
	}
	sort.Slice(hidden, func(i, j int) bool { return hidden[i].a < hidden[j].a })
	var segs [][2]float64
	cur := start
	for _, h := range hidden {
		if h.a > cur {
			segs = append(segs, [2]float64{cur, h.a})
		}
		if h.b > cur {
			cur = h.b
		}
	}
	if cur < end {
		segs = append(segs, [2]float64{cur, end})
	}
	return segs
}

// IsTablePaper reports whether a template should open in the table editor.
func IsTablePaper(t *PaperTemplate) bool {
	if t == nil {
		return false
	}
	if t.TableData != nil {
		return true
	}
	return IsTableTemplate(t.CustomLinesData)
}

// NormalizeTableTemplate ensures a table template carries both table_data and
// regenerated custom_lines_data (mirrors NotebookEditor.set_template backfill).
func NormalizeTableTemplate(t *PaperTemplate) {
	if t == nil {
		return
	}
	if t.TableData != nil {
		if td, ok := TableDataFromMap(t.TableData); ok {
			t.CustomLinesData = TableToCustomLines(td)
			t.TemplateType = "custom"
		}
		return
	}
	if td, ok := TableDataFromCustomLines(t.CustomLinesData); ok {
		t.TableData = td.ToMap()
		t.TemplateType = "custom"
	}
}
