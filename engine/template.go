package engine

import (
	"encoding/json"
	"os"
)

// TemplateLine is one template line (horizontal or vertical).
type TemplateLine struct {
	Y        float64 `json:"y"`
	XStart   float64 `json:"x_start"`
	XEnd     float64 `json:"x_end"`
	LineType string  `json:"line_type"`
}

// PaperTemplate mirrors models.paper_template.PaperTemplate.
type PaperTemplate struct {
	Name            string                   `json:"name"`
	PaperWidth      float64                  `json:"paper_width"`
	PaperHeight     float64                  `json:"paper_height"`
	MarginTop       float64                  `json:"margin_top"`
	MarginBottom    float64                  `json:"margin_bottom"`
	MarginLeft      float64                  `json:"margin_left"`
	MarginRight     float64                  `json:"margin_right"`
	TemplateType    string                   `json:"template_type"`
	ColSpacing      float64                  `json:"col_spacing"`
	Lines           []TemplateLine           `json:"lines"`
	CustomLinesData []map[string]interface{} `json:"custom_lines_data"`
	TableData       map[string]interface{}   `json:"table_data"`
	PageCount       int                      `json:"page_count,omitempty"`
}

// RowCount returns the number of writeable horizontal rows on one page.
func (t PaperTemplate) RowCount() int {
	n := 0
	for _, l := range t.Lines {
		switch l.LineType {
		case "solid", "dashed", "dotted", "":
			n++
		}
	}
	return n
}

// LinedPaper builds the built-in lined template.
func LinedPaper(lineSpacing, paperWidth, paperHeight, colSpacing float64) PaperTemplate {
	ml, mr, mt, mb := 25.0, 25.0, 20.0, 20.0
	t := PaperTemplate{
		Name: "横线本", PaperWidth: paperWidth, PaperHeight: paperHeight,
		MarginTop: mt, MarginBottom: mb, MarginLeft: ml, MarginRight: mr,
		TemplateType: "lined", ColSpacing: colSpacing, PageCount: 1,
	}
	for y := mt; y <= paperHeight-mb; y += lineSpacing {
		t.Lines = append(t.Lines, TemplateLine{Y: y, XStart: ml, XEnd: paperWidth - mr, LineType: "solid"})
	}
	if colSpacing > 0 {
		for x := ml; x <= paperWidth-mr+0.01; x += colSpacing {
			t.Lines = append(t.Lines, TemplateLine{Y: x, XStart: mt, XEnd: paperHeight - mb, LineType: "vertical"})
		}
	}
	return t
}

// GridPaper builds the built-in grid template.
func GridPaper(cellSize, paperWidth, paperHeight float64) PaperTemplate {
	t := LinedPaper(cellSize, paperWidth, paperHeight, cellSize)
	t.Name = "方格本"
	return t
}

// LetterPaper builds the built-in letter template.
func LetterPaper() PaperTemplate {
	w, h, ml, mr, mt, mb := 210.0, 297.0, 25.0, 25.0, 20.0, 20.0
	t := PaperTemplate{
		Name: "信纸", PaperWidth: w, PaperHeight: h,
		MarginTop: mt, MarginBottom: mb, MarginLeft: ml, MarginRight: mr,
		TemplateType: "letter", PageCount: 1,
		Lines: []TemplateLine{{Y: mt, XStart: ml, XEnd: w - mr, LineType: "solid"}},
	}
	headerBottom := mt + 30.0
	t.Lines = append(t.Lines, TemplateLine{Y: headerBottom, XStart: ml, XEnd: w - mr, LineType: "dashed"})
	for y := headerBottom + 10.0; y <= h-mb; y += 10.0 {
		t.Lines = append(t.Lines, TemplateLine{Y: y, XStart: ml, XEnd: w - mr, LineType: "solid"})
	}
	return t
}

// BlankPaper builds an empty A4 template.
func BlankPaper() PaperTemplate {
	return PaperTemplate{
		Name: "空白", PaperWidth: 210, PaperHeight: 297,
		MarginTop: 20, MarginBottom: 20, MarginLeft: 25, MarginRight: 25,
		TemplateType: "lined", PageCount: 1,
	}
}

// BuiltinTemplates mirrors TemplateManager.BUILTIN_TEMPLATES exactly.
func BuiltinTemplates() []PaperTemplate {
	t8 := LinedPaper(8, 210, 297, 0)
	t8.Name = "横线本 8mm"
	t10 := LinedPaper(10, 210, 297, 0)
	t10.Name = "横线本 10mm"
	g5 := GridPaper(5, 210, 297)
	g5.Name = "方格本 5mm"
	g10 := GridPaper(10, 210, 297)
	g10.Name = "方格本 10mm"
	return []PaperTemplate{t8, t10, g5, g10}
}

// LoadTemplate reads a papertemplate/v1 JSON file.
func LoadTemplate(path string) (PaperTemplate, error) {
	var t PaperTemplate
	data, err := os.ReadFile(path)
	if err != nil {
		return t, err
	}
	if err := json.Unmarshal(data, &t); err != nil {
		return t, err
	}
	if t.PageCount < 1 {
		t.PageCount = 1
	}
	return t, nil
}

// SaveTemplate writes a papertemplate/v1 JSON file.
func SaveTemplate(path string, t PaperTemplate) error {
	payload := map[string]interface{}{
		"format": "papertemplate/v1",
		"name": t.Name, "paper_width": t.PaperWidth, "paper_height": t.PaperHeight,
		"margin_top": t.MarginTop, "margin_bottom": t.MarginBottom,
		"margin_left": t.MarginLeft, "margin_right": t.MarginRight,
		"template_type": t.TemplateType, "col_spacing": t.ColSpacing,
		"lines": t.Lines, "custom_lines_data": t.CustomLinesData, "table_data": t.TableData,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}
