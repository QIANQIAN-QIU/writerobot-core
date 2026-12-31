package engine

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTEARoundtrip(t *testing.T) {
	msg := []byte("blood8\x00真实手写\x01\x02\x03")
	enc := QQTEAEncrypt(msg)
	if len(enc)%8 != 0 {
		t.Fatalf("encrypted length %d not multiple of 8", len(enc))
	}
	dec, err := QQTEADecrypt(enc)
	if err != nil {
		t.Fatal(err)
	}
	if string(dec) != string(msg) {
		t.Fatalf("roundtrip mismatch: got %q, want %q", dec, msg)
	}
}

func TestGFontParseWriteRoundtrip(t *testing.T) {
	path := filepath.Join("..", "..", "write_robot", "gfont", "blood8_kvenjoy_blood8.gfont")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("font not found: %v", err)
	}
	sf, err := ParseGFont(data, path)
	if err != nil {
		t.Fatalf("ParseGFont: %v", err)
	}
	if len(sf.Chars) < 100 {
		t.Fatalf("too few chars: %d", len(sf.Chars))
	}
	// Python's GFontWriter defaults to version 8 (underscore codepoint entry names).
	raw, err := WriteGFont(sf, 8)
	if err != nil {
		t.Fatal(err)
	}
	sf2, err := ParseGFont(raw, "roundtrip.gfont")
	if err != nil {
		t.Fatal(err)
	}
	if len(sf2.Chars) != len(sf.Chars) {
		t.Fatalf("char count mismatch: %d vs %d", len(sf2.Chars), len(sf.Chars))
	}
	for cp, sc := range sf.Chars {
		other, ok := sf2.Chars[cp]
		if !ok || len(other.Strokes) != len(sc.Strokes) {
			t.Fatalf("char %U mismatch", cp)
		}
	}
}

func TestAxisInvolution(t *testing.T) {
	axes := []AxisConfig{
		{Up: "Y+", Right: "X+"}, {Up: "Y-", Right: "X+"},
		{Up: "X+", Right: "Y-"}, {Up: "X-", Right: "Y+"},
	}
	for _, ax := range axes {
		x, y := 37.25, 128.5
		mx, my := MapPoint(x, y, ax)
		rx, ry := MapPoint(mx, my, ax)
		if math.Abs(rx-x) > 1e-9 || math.Abs(ry-y) > 1e-9 {
			t.Fatalf("axis %+v not involution: (%v,%v) -> (%v,%v)", ax, x, y, rx, ry)
		}
	}
}

func TestSimulatorZConvention(t *testing.T) {
	// pen_down_z=5.0 > pen_up_z=0.0; never infer pen state from "Z is small".
	lines := []string{
		"G21", "G90", "G0 Z0.0",
		"G0 X10.00 Y20.00 Z0.0",
		"G0 Z5.00",
		"G1 X15.00 Y20.00 F8000",
		"G0 Z0.0",
		"G0 X20.00 Y20.00",
		"M2",
	}
	tr := Simulate(lines, 0.0, 5.0)
	if len(tr.Draw) != 1 || tr.Lifts != 1 {
		t.Fatalf("unexpected trace: draw=%d lifts=%d", len(tr.Draw), tr.Lifts)
	}
	if math.Abs(tr.InkLength()-5.0) > 1e-6 {
		t.Fatalf("ink length %.4f != 5.0", tr.InkLength())
	}
}

func TestSettingsINICompatibility(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "setting.ini")
	s := DefaultSettings()
	s.WriteParams.Speed = 12345
	s.WriteParams.PenDownZ = 4.25
	s.Axis = AxisConfig{Up: "Y-", Right: "X-"}
	s.FontPaths = []string{"C:/fonts/a.gfont"}
	if err := SaveSettings(path, s); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.WriteParams.Speed != 12345 || math.Abs(got.WriteParams.PenDownZ-4.25) > 1e-9 ||
		got.Axis.Up != "Y-" || len(got.FontPaths) != 1 {
		t.Fatalf("settings roundtrip mismatch: %+v", got)
	}
}

func TestBuiltinTemplates(t *testing.T) {
	tmpls := BuiltinTemplates()
	if len(tmpls) != 4 {
		t.Fatalf("expected 4 builtin templates (same as Python), got %d", len(tmpls))
	}
	for _, tmpl := range tmpls {
		if len(BuildRowDefs(&tmpl, 10)) == 0 {
			t.Fatalf("template %q has no rows", tmpl.Name)
		}
	}
}

func TestRowDefsUseBetweenLineContract(t *testing.T) {
	tmpl := LinedPaper(10, 210, 297, 0)
	rows := BuildRowDefs(&tmpl, 10)
	// Lines at 20,30,...,280? (<=277) -> 26 lines -> 25 rows BETWEEN them.
	if len(rows) != 25 {
		t.Fatalf("expected 25 rows between 26 lines, got %d", len(rows))
	}
	if rows[0] != [4]float64{20, 30, 25, 185} {
		t.Fatalf("first row = %v, want [20 30 25 185]", rows[0])
	}
	// Single-line fallback: row ends at the line.
	one := PaperTemplate{Name: "one", PaperWidth: 210, PaperHeight: 297, MarginTop: 20,
		MarginLeft: 25, MarginRight: 25, Lines: []TemplateLine{{Y: 50, XStart: 25, XEnd: 185, LineType: "solid"}}}
	rows = BuildRowDefs(&one, 10)
	if len(rows) != 1 || rows[0][0] != 40 || rows[0][1] != 50 {
		t.Fatalf("single-line fallback wrong: %v", rows)
	}
	// No lines fallback: implicit rows at font_size*1.2.
	none := BlankPaper()
	rows = BuildRowDefs(&none, 10)
	if len(rows) == 0 || rows[0][0] != 20 || math.Abs(rows[0][1]-32) > 1e-9 {
		t.Fatalf("no-line fallback wrong: %v", rows[0])
	}
}

func TestCustomTemplateRowDefsSplitByVerticals(t *testing.T) {
	table := &TableTemplateData{
		Rows: []float64{10, 10}, Cols: []float64{50, 60, 40},
		MarginTop: 20, MarginLeft: 25, MergedCells: []TableCell{}, CellAlignments: map[string]int{},
	}
	raw := TableToCustomLines(table)
	tmpl := PaperTemplate{Name: "表格", PaperWidth: 210, PaperHeight: 297, TemplateType: "custom",
		MarginTop: 20, MarginLeft: 25, CustomLinesData: raw}
	rows := BuildRowDefs(&tmpl, 10)
	// 2 rows x 3 cells = 6 row segments.
	if len(rows) != 6 {
		t.Fatalf("expected 6 cell rows, got %d: %v", len(rows), rows)
	}
	if rows[0] != [4]float64{20, 30, 25, 75} || rows[1] != [4]float64{20, 30, 75, 135} || rows[2] != [4]float64{20, 30, 135, 175} {
		t.Fatalf("unexpected cell splits: %v %v %v", rows[0], rows[1], rows[2])
	}
	// Merged cell hides internal lines: merge (0,0)-(0,1) -> row 0 has 2 segments.
	table.MergeCells(0, 0, 1, 2)
	tmpl.CustomLinesData = TableToCustomLines(table)
	rows = BuildRowDefs(&tmpl, 10)
	if len(rows) != 5 {
		t.Fatalf("after merge expected 5 segments, got %d: %v", len(rows), rows)
	}
}

func TestGCodeHeaderFooter(t *testing.T) {
	params := DefaultWriteParams()
	rows := [][4]float64{{20, 20, 25, 185}, {30, 30, 25, 185}}
	rules := params.ToWritingRules(rows, 297, 2)
	p := NewPipeline()
	p.Font = &FontData{Name: "test", EmSize: 300, DefaultAdvanceWidth: 600, Chars: map[rune]CharGlyph{}}
	p.Rules = &rules
	p.ComputePositions("")
	idx := 0
	axis := DefaultAxisConfig()
	p.HasAxis = true
	p.Axis = axis
	tmpl := LinedPaper(10, 210, 297, 0)
	lines := GenerateGCode(p.GetMachineData(&idx), params, &tmpl, &axis, &idx, 0, -1, false, "test")
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"G21", "G90", "G0 Z0.0", "M2", "; Font: test"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("G-code missing %q:\n%s", want, joined)
		}
	}
}

func TestTableLayoutBasics(t *testing.T) {
	td := &TableTemplateData{
		Rows: []float64{10, 10}, Cols: []float64{50, 60},
		MarginTop: 20, MarginLeft: 25, MergedCells: []TableCell{}, CellAlignments: map[string]int{},
	}
	font := &FontData{
		Name: "testfont", EmSize: 100, DefaultAdvanceWidth: 600,
		Chars: map[rune]CharGlyph{
			'字': {AdvanceWidth: 80, GCode: []string{"G0 X0 Y0", "G1 X10 Y10", "G0 X20 Y20", "G1 X30 Y30"}},
		},
	}
	params := DefaultWriteParams()
	params.FontSize = 5
	params.Layout.VerticalOffsetMax = 0
	chars := ComputeTableLayout(TableLayoutInput{
		Table: td, Lines: []string{"字\t字", "字"}, Font: font, FontSize: 5,
		Params: params, Seed: 0, Punct: map[string]PunctRule{},
	})
	if len(chars) != 3 {
		t.Fatalf("expected 3 chars, got %d", len(chars))
	}
	// Cell font size is clamped by min(rowHeight, colWidth)*0.85 = 8.5 -> min(5, 8.5) = 5.
	if math.Abs(chars[0].EffectiveFontSize-5) > 1e-9 {
		t.Fatalf("effective size = %v, want 5", chars[0].EffectiveFontSize)
	}
	if chars[0].Segments == nil {
		t.Fatalf("expected segments for table char")
	}
	drawSegs := 0
	for _, s := range chars[0].Segments {
		if s.Draw != 0 {
			drawSegs++
		}
	}
	if drawSegs != 2 {
		t.Fatalf("expected 2 draw segments, got %d", drawSegs)
	}
	// Cell 2 (row 0 col 1) starts at marginLeft + 50 = 75 plus left margin 0..0.5.
	if chars[1].X < 75 || chars[1].X > 75.6 {
		t.Fatalf("second cell x = %v, want within [75, 75.6]", chars[1].X)
	}
}

func TestMissingCharsAndAdjustPersistence(t *testing.T) {
	main := &FontData{Name: "main", EmSize: 100, Chars: map[rune]CharGlyph{
		'。': {AdvanceWidth: 60}, '写': {AdvanceWidth: 60},
	}}
	other := &FontData{Name: "other", EmSize: 100, Chars: map[rune]CharGlyph{
		'.': {AdvanceWidth: 30},
	}}
	loaded := map[string]*FontData{"main": main, "other": other}
	// '字' exists in no loaded font -> reported missing.
	missing := ScanMissingChars("写字", main, loaded)
	if len(missing) != 1 || missing[0].Char != "字" {
		t.Fatalf("unexpected missing: %+v", missing)
	}
	// Any char present in another loaded font is NOT missing (Python _scan_missing semantics).
	if got := ScanMissingChars("写.", main, loaded); len(got) != 0 {
		t.Fatalf("char present in other loaded font should not be missing: %+v", got)
	}
	// Punct substitution: '，' missing everywhere, similar ',' exists in main.
	main.Chars[','] = CharGlyph{AdvanceWidth: 30}
	missing = ScanMissingChars("，", main, loaded)
	if len(missing) != 1 || !missing[0].IsPunct || len(missing[0].SimilarPuncts) != 1 || missing[0].SimilarPuncts[0] != "," {
		t.Fatalf("unexpected punct missing: %+v", missing)
	}
	if got := ApplySubstitutions("你好，世界", map[string]string{"，": ","}); got != "你好,世界" {
		t.Fatalf("substitution failed: %q", got)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "font.json")
	entries := map[string]*CharAdjustment{"字": {Char: "字", FontName: "other", FontPath: "C:/x.gfont", FontSize: 8, ScaleX: 1, ScaleY: 1, Rotation: 3, OffsetX: 1, OffsetY: -1}}
	if err := SaveCharAdjustments(path, entries); err != nil {
		t.Fatal(err)
	}
	loadedAdj := LoadCharAdjustments(path)
	if loadedAdj["字"] == nil || loadedAdj["字"].FontName != "other" || loadedAdj["字"].FontSize != 8 || loadedAdj["字"].Rotation != 3 {
		t.Fatalf("adjustment roundtrip failed: %+v", loadedAdj["字"])
	}
	// Engine sync: unified font size ignores font_size override.
	synced := AdjustmentsForEngine(entries, loaded, true)
	if synced["字"].FontSize != 0 || synced["字"].FontName != "other" {
		t.Fatalf("unified sync wrong: %+v", synced["字"])
	}
	synced = AdjustmentsForEngine(entries, loaded, false)
	if synced["字"].FontSize != 8 {
		t.Fatalf("non-unified sync wrong: %+v", synced["字"])
	}
}

func TestFirmwareParseAndFormat(t *testing.T) {
	params := ParseFirmwareParams([]string{"$0=10", "$1=25", "$100=80.000", "$11=0.010", "ok"})
	if params[0] != 10 || params[100] != 80 || params[11] != 0.01 {
		t.Fatalf("parse failed: %v", params)
	}
	if got := FormatFirmwareParamCommand(0, 10); got != "$0=10" {
		t.Fatalf("format int: %s", got)
	}
	if got := FormatFirmwareParamCommand(11, 0.01); got != "$11=0.01" {
		t.Fatalf("format float: %s", got)
	}
	if len(FirmwareParamDefs) != 34 || len(FirmwareParamGroups()) != 9 {
		t.Fatalf("firmware defs count=%d groups=%d", len(FirmwareParamDefs), len(FirmwareParamGroups()))
	}
}

func TestWRDAndGCodeExportFormat(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.wrd")
	tmpl := LinedPaper(10, 210, 297, 0)
	tmpl.Name = "测试模板"
	if err := SaveWRD(path, []string{"第一行", "第二行"}, []string{"\n", ""}, []int{1, 2}, 2, tmpl); err != nil {
		t.Fatal(err)
	}
	doc, tmpl2, err := LoadWRD(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Lines) != 2 || doc.Lines[0] != "第一行" || doc.PageCount != 2 || tmpl2.Name != "测试模板" || doc.LineAlignments[0] != 1 {
		t.Fatalf("wrd roundtrip failed: %+v tmpl=%+v", doc, tmpl2)
	}
	g := FormatGCodeFile([]string{"G21", "G90"}, "marlin")
	if !strings.HasPrefix(g, "; Marlin GCode\nG28 ; Home all axes\nG21\nG90\n") {
		t.Fatalf("marlin format wrong: %q", g)
	}
	g = FormatGCodeFile([]string{"G21"}, "grbl")
	if !strings.HasPrefix(g, "; GRBL GCode\nG21\n") {
		t.Fatalf("grbl format wrong: %q", g)
	}
}

// Golden values produced by the original Python TableEditor._recompute_positions
// on gfont/blood8_kvenjoy_blood8.gfont (merged title row, centered/right cells).
func TestTableLayoutPythonParity(t *testing.T) {
	path := filepath.Join("..", "..", "write_robot", "gfont", "blood8_kvenjoy_blood8.gfont")
	fd, err := LoadFont(path)
	if err != nil {
		t.Skipf("font missing: %v", err)
	}
	td := &TableTemplateData{
		Rows: []float64{20, 20, 20}, Cols: []float64{60, 60},
		MarginTop: 20, MarginLeft: 25, MergedCells: []TableCell{}, CellAlignments: map[string]int{},
	}
	td.MergeCells(0, 0, 1, 2)
	td.SetCellAlignment(1, 0, 1)
	td.SetCellAlignment(2, 1, 2)
	params := DefaultWriteParams()
	chars := ComputeTableLayout(TableLayoutInput{
		Table: td, Lines: []string{"标题", "字A\t字B", "字C\t字D"},
		Font: fd, FontSize: params.FontSize, Params: params, Seed: 0,
		Punct: params.PunctSettings.Rules,
	})
	want := []struct {
		ch   rune
		idx  int
		x, y float64
	}{
		{'标', 0, 25.4222, 35.1137}, {'题', 1, 44.8156, 35.1271},
		{'字', 2, 44.8420, 54.8578}, {'A', 3, 58.1845, 54.9184},
		{'字', 4, 85.1180, 54.9845}, {'B', 5, 99.0131, 54.8887},
		{'字', 6, 25.3967, 75.1233}, {'C', 7, 38.8635, 75.0226},
		{'字', 8, 124.3922, 75.1443}, {'D', 9, 138.2120, 75.0560},
	}
	if len(chars) != len(want) {
		t.Fatalf("char count = %d, want %d", len(chars), len(want))
	}
	for i, w := range want {
		c := chars[i]
		if c.Char != string(w.ch) || c.CharIndex != w.idx {
			t.Fatalf("char %d: got %q idx %d, want %q idx %d", i, c.Char, c.CharIndex, string(w.ch), w.idx)
		}
		if math.Abs(c.X-w.x) > 2e-3 || math.Abs(c.Y-w.y) > 2e-3 || math.Abs(c.EffectiveFontSize-10) > 1e-9 {
			t.Fatalf("char %d (%s): got x=%.4f y=%.4f size=%.2f, want x=%.4f y=%.4f size=10",
				i, c.Char, c.X, c.Y, c.EffectiveFontSize, w.x, w.y)
		}
	}
}

func TestSoftWrapParityWithPython(t *testing.T) {
	path := filepath.Join("..", "..", "write_robot", "gfont", "blood8_kvenjoy_blood8.gfont")
	fd, err := LoadFont(path)
	if err != nil {
		t.Skipf("font missing: %v", err)
	}
	params := DefaultWriteParams()
	rules := params.ToWritingRules(nil, 297, 1)
	p := NewPipeline()
	p.Font = fd
	p.Rules = &rules
	text := strings.Repeat("写字机器人排版测试", 20)
	parts := p.ComputeLineBreaks(text, 160.0, 0.0, 0)
	if len(parts) != 20 {
		t.Fatalf("parts = %d, want 20 (Python golden)", len(parts))
	}
	for i, part := range parts {
		if len([]rune(part)) != 9 {
			t.Fatalf("part %d len = %d, want 9", i, len([]rune(part)))
		}
	}
	if strings.Join(parts, "") != text {
		t.Fatal("line breaks lost characters")
	}
}

func TestGetFontInfoFastParityAndJSONNames(t *testing.T) {
	paths, _ := filepath.Glob(filepath.Join("..", "..", "write_robot", "gfont", "*.gfont"))
	if len(paths) == 0 {
		t.Skip("no gfont files")
	}
	for _, p := range paths {
		slow := GetFontInfo(p)
		fast := GetFontInfoFast(p)
		if !fast.Valid || fast.Name != slow.Name || fast.EmSize != slow.EmSize || fast.NumChars != slow.NumChars {
			t.Fatalf("fast info mismatch on %s: slow=%+v fast=%+v", p, slow, fast)
		}
	}
	raw, err := json.Marshal(GetFontInfoFast(paths[0]))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"em_size", "num_chars", "version", "name", "valid"} {
		if _, ok := m[k]; !ok {
			t.Fatalf("FontInfo JSON missing %q: %s", k, raw)
		}
	}
}

func TestGridPaperRulesClampToCell(t *testing.T) {
	tmpl := GridPaper(5, 210, 297)
	p := DefaultWriteParams()
	p.FontSize = 10
	r := DefaultWritingRules(tmpl, p, nil, nil)
	if r.FontSize > 4.5+1e-9 || r.TabWidthMin != 5 || r.TabWidthMax != 5 {
		t.Fatalf("grid rules not clamped: size=%v tab=%v..%v", r.FontSize, r.TabWidthMin, r.TabWidthMax)
	}
	if r.CNCharSpacingMax != 0 || r.ENCharSpacingMax != 0 || r.VerticalOffsetMax != 0 {
		t.Fatalf("grid random jitter not disabled: %+v", r)
	}
	// Lined paper must keep the original font size and jitter.
	lined := DefaultWritingRules(LinedPaper(10, 210, 297, 0), p, nil, nil)
	if lined.FontSize != 10 || lined.CNCharSpacingMax <= 0 {
		t.Fatalf("lined rules unexpectedly changed: %+v", lined)
	}
}

func TestGridPaperOneCharPerCell(t *testing.T) {
	path := filepath.Join("..", "..", "write_robot", "gfont", "blood8_kvenjoy_blood8.gfont")
	fd, err := LoadFont(path)
	if err != nil {
		t.Skipf("font missing: %v", err)
	}
	tmpl := GridPaper(10, 210, 297)
	p := DefaultWriteParams()
	p.FontSize = 10
	rules := DefaultWritingRules(tmpl, p, nil, nil)
	rules.RowDefs = BuildRowDefs(&tmpl, rules.FontSize)
	pipe := NewPipeline()
	pipe.Font = fd
	pipe.Rules = &rules
	pipe.ComputePositions("发123456")
	chars := pipe.LastChars()
	want := []string{"发", "1", "2", "3", "4", "5", "6"}
	if len(chars) != len(want) {
		t.Fatalf("char count = %d, want %d", len(chars), len(want))
	}
	for i, c := range chars {
		if c.Char != want[i] {
			t.Fatalf("char %d = %q, want %q", i, c.Char, want[i])
		}
		// Each character starts one 10mm cell after the previous one.
		wantX := 25.0 + float64(i)*10.0
		if math.Abs(c.X-wantX) > 1e-6 {
			t.Fatalf("char %d (%s) x = %.3f, want %.3f (one cell step)", i, c.Char, c.X, wantX)
		}
	}
}
