package engine

import (
	"encoding/json"
	"os"
	"sort"
)

// WritingRules is the coordinate contract produced by the writing-area provider.
// All row_defs y values are global multi-page millimetres.
type WritingRules struct {
	RowDefs                 [][4]float64 `json:"row_defs"`
	OriginX                 float64      `json:"origin_x"`
	OriginY                 float64      `json:"origin_y"`
	FontSize                float64      `json:"font_size"`
	LineSpacing             float64      `json:"line_spacing"`
	CNCharSpacingMin        float64      `json:"cn_char_spacing_min"`
	CNCharSpacingMax        float64      `json:"cn_char_spacing_max"`
	ENCharSpacingMin        float64      `json:"en_char_spacing_min"`
	ENCharSpacingMax        float64      `json:"en_char_spacing_max"`
	CNSpaceWidthMin         float64      `json:"cn_space_width_min"`
	CNSpaceWidthMax         float64      `json:"cn_space_width_max"`
	ENSpaceWidthMin         float64      `json:"en_space_width_min"`
	ENSpaceWidthMax         float64      `json:"en_space_width_max"`
	TabWidthMin             float64      `json:"tab_width_min"`
	TabWidthMax             float64      `json:"tab_width_max"`
	VerticalOffsetMin       float64      `json:"vertical_offset_min"`
	VerticalOffsetMax       float64      `json:"vertical_offset_max"`
	SmartOffsetEnabled      bool         `json:"smart_offset_enabled"`
	TiltAngleMin            float64      `json:"tilt_angle_min"`
	TiltAngleMax            float64      `json:"tilt_angle_max"`
	Rotate180               bool         `json:"rotate_180"`
	FirstLineIndent         float64      `json:"first_line_indent"`
	FirstLineIndentEnabled  bool         `json:"first_line_indent_enabled"`
	FirstCharNoAlign        bool         `json:"first_char_no_align"`
	FirstCharOffsetMin      float64      `json:"first_char_offset_min"`
	FirstCharOffsetMax      float64      `json:"first_char_offset_max"`
	LinesPerPage            int          `json:"lines_per_page"`
	PageGap                 float64      `json:"page_gap"`
	PageHeight              float64      `json:"page_height"`
	PageCount               int          `json:"page_count"`
	RowsPerPage             int          `json:"rows_per_page"`
	LineAlignments          []int        `json:"line_alignments"`
	LineBreakTypes          []string     `json:"line_break_types"`
	DefaultAlignment        int          `json:"default_alignment"`
	VerticalAlignment       int          `json:"vertical_alignment"`
	PunctRules              map[string]PunctRule `json:"punct_rules"`
	ColSpacing              float64      `json:"col_spacing"`
	IsGridMode              bool         `json:"is_grid_mode"`
}

// PunctRule mirrors models.write_params.PunctRule.
type PunctRule struct {
	Scale     float64 `json:"scale"`
	Alignment int     `json:"alignment"`
}

// LayoutParams mirrors models.write_params.LayoutParams.
type LayoutParams struct {
	CNCharSpacingMin       float64 `json:"cn_char_spacing_min"`
	CNCharSpacingMax       float64 `json:"cn_char_spacing_max"`
	ENCharSpacingMin       float64 `json:"en_char_spacing_min"`
	ENCharSpacingMax       float64 `json:"en_char_spacing_max"`
	CNSpaceWidthMin        float64 `json:"cn_space_width_min"`
	CNSpaceWidthMax        float64 `json:"cn_space_width_max"`
	ENSpaceWidthMin        float64 `json:"en_space_width_min"`
	ENSpaceWidthMax        float64 `json:"en_space_width_max"`
	FirstLineIndent        float64 `json:"first_line_indent"`
	FirstLineIndentEnabled bool    `json:"first_line_indent_enabled"`
	VerticalOffsetMin      float64 `json:"vertical_offset_min"`
	VerticalOffsetMax      float64 `json:"vertical_offset_max"`
	SmartOffsetEnabled     bool    `json:"smart_offset_enabled"`
	PathMode               string  `json:"path_mode"`
	FirstCharNoAlign       bool    `json:"first_char_no_align"`
	FirstCharOffsetMin     float64 `json:"first_char_offset_min"`
	FirstCharOffsetMax     float64 `json:"first_char_offset_max"`
	TabWidthMin            float64 `json:"tab_width_min"`
	TabWidthMax            float64 `json:"tab_width_max"`
}

// DeformParams mirrors models.write_params.DeformParams.
type DeformParams struct {
	BasicDeformEnabled bool    `json:"basic_deform_enabled"`
	CharFatThin        float64 `json:"char_fat_thin"`
	CharTallShort      float64 `json:"char_tall_short"`
	CharRotation       float64 `json:"char_rotation"`
	StrokeDeform       float64 `json:"stroke_deform"`
	RandomRemoveTail   bool    `json:"random_remove_tail"`
	ShapeDeformEnabled bool    `json:"shape_deform_enabled"`
	ShapeDeformLevel   int     `json:"shape_deform_level"`
}

// PunctSettings holds per-character punctuation scale/alignment overrides.
type PunctSettings struct {
	Rules map[string]PunctRule `json:"rules"`
}

// WriteParams is the full pen/layout configuration (JSON compatible with Python).
type WriteParams struct {
	Speed           int    `json:"speed"`
	PenDownZ        float64 `json:"pen_down_z"`
	PenUpZ          float64 `json:"pen_up_z"`
	ZSpeed          int    `json:"z_speed"`
	ZSpeedEnabled   bool   `json:"z_speed_enabled"`
	TiltAngleMin    float64 `json:"tilt_angle_min"`
	TiltAngleMax    float64 `json:"tilt_angle_max"`
	FontSize        float64 `json:"font_size"`
	UnifiedFontSize bool   `json:"unified_font_size"`
	LineSpacing     float64 `json:"line_spacing"`
	CharSpacing     float64 `json:"char_spacing"`
	Rotate180       bool   `json:"rotate_180"`
	RotateOddPages  bool   `json:"rotate_odd_pages"`
	RotateEvenPages bool   `json:"rotate_even_pages"`
	RotateMode      int    `json:"rotate_mode"`
	Layout          LayoutParams  `json:"layout"`
	Deform          DeformParams  `json:"deform"`
	PunctSettings   PunctSettings `json:"punct_settings"`
}

// AxisConfig describes machine axis directions.
type AxisConfig struct {
	Up      string `json:"up"`
	Right   string `json:"right"`
	InvertZ bool   `json:"invert_z"`
}

// DefaultAxisConfig matches the app's factory settings.
func DefaultAxisConfig() AxisConfig {
	return AxisConfig{Up: "Y+", Right: "X+"}
}

// CharAdjustment is a per-character override used by the char-tweak dialog.
// Field names and JSON keys match Python's CharAdjustEntry for font.json compat.
type CharAdjustment struct {
	Char      string  `json:"char"`
	FontName  string  `json:"font_name"`
	FontPath  string  `json:"font_path"`
	FontSize  float64 `json:"font_size"`
	ScaleX    float64 `json:"scale_x"`
	ScaleY    float64 `json:"scale_y"`
	Rotation  float64 `json:"rotation"`
	OffsetX   float64 `json:"offset_x"`
	OffsetY   float64 `json:"offset_y"`
}

// DefaultPunctRules returns the built-in punctuation rule set. All scales
// default to 1.0; users can shrink/enlarge individual punctuation as needed.
func DefaultPunctRules() map[string]PunctRule {
	return map[string]PunctRule{
		"。": {1.0, 0}, "，": {1.0, 0}, ",": {1.0, 0}, ".": {1.0, 0},
		"、": {1.0, 0}, "！": {1.0, 1}, "？": {1.0, 1}, "!": {1.0, 1}, "?": {1.0, 1},
		"…": {1.0, 0}, "—": {1.0, 1}, "～": {1.0, 1}, "~": {1.0, 1},
		"“": {1.0, 2}, "”": {1.0, 2}, "‘": {1.0, 2}, "’": {1.0, 2},
		"\"": {1.0, 2}, "'": {1.0, 2},
		"：": {1.0, 1}, "；": {1.0, 1}, ":": {1.0, 1}, ";": {1.0, 1},
	}
}

// DefaultWriteParams returns factory pen parameters.
func DefaultWriteParams() WriteParams {
	return WriteParams{
		Speed: 8000, PenDownZ: 5.0, PenUpZ: 0.0, ZSpeed: 300, ZSpeedEnabled: false,
		FontSize: 10.0, UnifiedFontSize: true, LineSpacing: 15.0, CharSpacing: 2.0,
		RotateMode: 0,
		Layout: LayoutParams{
			CNCharSpacingMin: 0.5, CNCharSpacingMax: 1.2,
			ENCharSpacingMin: 0.3, ENCharSpacingMax: 1.0,
			CNSpaceWidthMin: 5.0, CNSpaceWidthMax: 7.0,
			ENSpaceWidthMin: 1.5, ENSpaceWidthMax: 3.5,
			FirstLineIndent: 16.0, VerticalOffsetMax: 0.15,
			PathMode: "bow", FirstCharOffsetMax: 5.0,
			TabWidthMin: 8.0, TabWidthMax: 12.0,
		},
		Deform: DeformParams{
			CharFatThin: 100, CharTallShort: 100, RandomRemoveTail: true,
			ShapeDeformLevel: 3,
		},
		PunctSettings: PunctSettings{Rules: DefaultPunctRules()},
	}
}

// DefaultWritingRules builds rules from a paper template and write params.
// Row definitions follow the real app contract: rows live BETWEEN adjacent
// horizontal lines (never on the line itself), with single-line / no-line
// fallbacks and custom-template / table cell splitting handled by BuildRowDefs.
func DefaultWritingRules(tmpl PaperTemplate, p WriteParams, lineAlignments []int, lineBreakTypes []string) WritingRules {
	pageCount := tmpl.PageCount
	if pageCount < 1 {
		pageCount = 1
	}
	single := BuildRowDefs(&tmpl, p.FontSize)
	linesPerPage := len(single)
	if linesPerPage < 1 {
		linesPerPage = 1
	}
	rows := BuildMultiPageRowDefs(single, pageCount, tmpl.PaperHeight, 10.0)

	// machine_origin: topmost horizontal line's left end (EditorState.__post_init__).
	originX, originY := tmpl.MarginLeft, tmpl.MarginTop
	var hLines []TemplateLine
	for _, l := range tmpl.Lines {
		if l.LineType == "solid" || l.LineType == "dashed" || l.LineType == "dotted" {
			hLines = append(hLines, l)
		}
	}
	if len(hLines) > 0 {
		sort.SliceStable(hLines, func(i, j int) bool { return hLines[i].Y < hLines[j].Y })
		originX, originY = hLines[0].XStart, hLines[0].Y
	}

	r := WritingRules{
		RowDefs: rows,
		OriginX: originX, OriginY: originY,
		FontSize: p.FontSize,
		LineSpacing: p.LineSpacing,
		CNCharSpacingMin: p.Layout.CNCharSpacingMin,
		CNCharSpacingMax: p.Layout.CNCharSpacingMax,
		ENCharSpacingMin: p.Layout.ENCharSpacingMin,
		ENCharSpacingMax: p.Layout.ENCharSpacingMax,
		CNSpaceWidthMin: p.Layout.CNSpaceWidthMin,
		CNSpaceWidthMax: p.Layout.CNSpaceWidthMax,
		ENSpaceWidthMin: p.Layout.ENSpaceWidthMin,
		ENSpaceWidthMax: p.Layout.ENSpaceWidthMax,
		TabWidthMin: p.Layout.TabWidthMin,
		TabWidthMax: p.Layout.TabWidthMax,
		VerticalOffsetMin: p.Layout.VerticalOffsetMin,
		VerticalOffsetMax: p.Layout.VerticalOffsetMax,
		SmartOffsetEnabled: p.Layout.SmartOffsetEnabled,
		TiltAngleMin: p.TiltAngleMin,
		TiltAngleMax: p.TiltAngleMax,
		Rotate180: p.Rotate180,
		FirstLineIndent: p.Layout.FirstLineIndent,
		FirstLineIndentEnabled: p.Layout.FirstLineIndentEnabled,
		FirstCharNoAlign: p.Layout.FirstCharNoAlign,
		FirstCharOffsetMin: p.Layout.FirstCharOffsetMin,
		FirstCharOffsetMax: p.Layout.FirstCharOffsetMax,
		LinesPerPage: linesPerPage,
		PageGap: 10.0,
		PageHeight: tmpl.PaperHeight,
		PageCount: pageCount,
		RowsPerPage: linesPerPage,
		LineAlignments: lineAlignments,
		LineBreakTypes: lineBreakTypes,
		DefaultAlignment: 0,
		PunctRules: p.PunctSettings.Rules,
		ColSpacing: tmpl.ColSpacing,
		IsGridMode: tmpl.ColSpacing > 0,
	}
	// Grid paper (col_spacing > 0): keep glyphs inside their squares.
	// The original engine only drew vertical lines; without clamping, a 10mm
	// font on 5mm grid cells spills across two cells and looks broken.
	if tmpl.ColSpacing > 0 {
		cell := tmpl.ColSpacing
		if r.FontSize > cell*0.9 {
			r.FontSize = cell * 0.9
		}
		r.TabWidthMin, r.TabWidthMax = cell, cell
		r.CNSpaceWidthMin, r.CNSpaceWidthMax = cell, cell
		r.ENSpaceWidthMin, r.ENSpaceWidthMax = cell, cell
		r.CNCharSpacingMin, r.CNCharSpacingMax = 0, 0
		r.ENCharSpacingMin, r.ENCharSpacingMax = 0, 0
		r.VerticalOffsetMin, r.VerticalOffsetMax = 0, 0
		r.SmartOffsetEnabled = false
	}
	if len(r.PunctRules) == 0 {
		r.PunctRules = DefaultPunctRules()
	}
	return r
}

// LoadWriteParams loads a JSON file written by Python's WriteParams.save().
func LoadWriteParams(path string) (WriteParams, error) {
	p := DefaultWriteParams()
	data, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return p, err
	}
	if p.PunctSettings.Rules == nil {
		p.PunctSettings.Rules = DefaultPunctRules()
	}
	return p, nil
}

// SaveWriteParams writes parameters in Python-compatible JSON format.
func SaveWriteParams(path string, p WriteParams) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// ToWritingRules converts WriteParams directly to WritingRules (for CLI tests).
func (p WriteParams) ToWritingRules(rows [][4]float64, pageHeight float64, linesPerPage int) WritingRules {
	return WritingRules{
		RowDefs: rows,
		FontSize: p.FontSize, LineSpacing: p.LineSpacing,
		CNCharSpacingMin: p.Layout.CNCharSpacingMin, CNCharSpacingMax: p.Layout.CNCharSpacingMax,
		ENCharSpacingMin: p.Layout.ENCharSpacingMin, ENCharSpacingMax: p.Layout.ENCharSpacingMax,
		CNSpaceWidthMin: p.Layout.CNSpaceWidthMin, CNSpaceWidthMax: p.Layout.CNSpaceWidthMax,
		ENSpaceWidthMin: p.Layout.ENSpaceWidthMin, ENSpaceWidthMax: p.Layout.ENSpaceWidthMax,
		TabWidthMin: p.Layout.TabWidthMin, TabWidthMax: p.Layout.TabWidthMax,
		VerticalOffsetMin: p.Layout.VerticalOffsetMin, VerticalOffsetMax: p.Layout.VerticalOffsetMax,
		SmartOffsetEnabled: p.Layout.SmartOffsetEnabled,
		TiltAngleMin: p.TiltAngleMin, TiltAngleMax: p.TiltAngleMax,
		Rotate180: p.Rotate180,
		FirstLineIndent: p.Layout.FirstLineIndent, FirstLineIndentEnabled: p.Layout.FirstLineIndentEnabled,
		FirstCharNoAlign: p.Layout.FirstCharNoAlign,
		FirstCharOffsetMin: p.Layout.FirstCharOffsetMin, FirstCharOffsetMax: p.Layout.FirstCharOffsetMax,
		LinesPerPage: linesPerPage, PageGap: 10.0, PageHeight: pageHeight, PageCount: 1,
		PunctRules: p.PunctSettings.Rules,
	}
}
