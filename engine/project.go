package engine

import (
	"encoding/json"
	"os"
	"strings"
)

// WRDTemplate is the template block embedded in .wrd documents.
type WRDTemplate struct {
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
}

// WRDDocument mirrors DocOpsMixin._save_wrd_file / _load_wrd_file.
type WRDDocument struct {
	Format          string      `json:"format"`
	Lines           []string    `json:"lines"`
	LineBreakTypes  []string    `json:"line_break_types"`
	LineAlignments  []int       `json:"line_alignments"`
	PageCount       int         `json:"page_count"`
	Template        WRDTemplate `json:"template"`
}

// SaveWRD writes a write_robot_doc/v1 document.
func SaveWRD(path string, lines, breakTypes []string, alignments []int, pageCount int, tmpl PaperTemplate) error {
	if alignments == nil {
		alignments = []int{}
	}
	if breakTypes == nil {
		breakTypes = []string{}
	}
	if lines == nil {
		lines = []string{""}
	}
	doc := WRDDocument{
		Format: "write_robot_doc/v1", Lines: lines, LineBreakTypes: breakTypes,
		LineAlignments: alignments, PageCount: pageCount,
		Template: WRDTemplate{
			Name: tmpl.Name, PaperWidth: tmpl.PaperWidth, PaperHeight: tmpl.PaperHeight,
			MarginTop: tmpl.MarginTop, MarginBottom: tmpl.MarginBottom,
			MarginLeft: tmpl.MarginLeft, MarginRight: tmpl.MarginRight,
			TemplateType: tmpl.TemplateType, ColSpacing: tmpl.ColSpacing,
			Lines: tmpl.Lines, CustomLinesData: tmpl.CustomLinesData,
		},
	}
	if doc.Template.CustomLinesData == nil {
		doc.Template.CustomLinesData = []map[string]interface{}{}
	}
	if doc.Template.Lines == nil {
		doc.Template.Lines = []TemplateLine{}
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// LoadWRD reads a write_robot_doc/v1 document and returns its template too.
func LoadWRD(path string) (WRDDocument, PaperTemplate, error) {
	var doc WRDDocument
	data, err := os.ReadFile(path)
	if err != nil {
		return doc, PaperTemplate{}, err
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return doc, PaperTemplate{}, err
	}
	td := doc.Template
	tmpl := PaperTemplate{
		Name: td.Name, PaperWidth: td.PaperWidth, PaperHeight: td.PaperHeight,
		MarginTop: td.MarginTop, MarginBottom: td.MarginBottom,
		MarginLeft: td.MarginLeft, MarginRight: td.MarginRight,
		TemplateType: td.TemplateType, ColSpacing: td.ColSpacing,
		Lines: td.Lines, CustomLinesData: td.CustomLinesData, PageCount: 1,
	}
	if doc.PageCount < 1 {
		doc.PageCount = 1
	}
	if tmpl.Name == "" {
		tmpl.Name = "自定义"
	}
	if tmpl.PaperWidth == 0 {
		tmpl.PaperWidth = 210
	}
	if tmpl.PaperHeight == 0 {
		tmpl.PaperHeight = 297
	}
	if tmpl.TemplateType == "" {
		tmpl.TemplateType = "lined"
	}
	return doc, tmpl, nil
}

// ProjectTemplate is the trimmed template block in .json project files.
type ProjectTemplate struct {
	Name         string  `json:"name"`
	PaperWidth   float64 `json:"paper_width"`
	PaperHeight  float64 `json:"paper_height"`
	MarginTop    float64 `json:"margin_top"`
	MarginBottom float64 `json:"margin_bottom"`
	MarginLeft   float64 `json:"margin_left"`
	MarginRight  float64 `json:"margin_right"`
}

// ProjectFile mirrors FileOpsMixin._save_to_path / _on_open_file JSON format.
type ProjectFile struct {
	Text     string          `json:"text"`
	Params   WriteParams     `json:"params"`
	Template ProjectTemplate `json:"template"`
}

// SaveProjectJSON writes the legacy JSON project file.
func SaveProjectJSON(path, text string, params WriteParams, tmpl PaperTemplate) error {
	doc := ProjectFile{
		Text: text, Params: params,
		Template: ProjectTemplate{
			Name: tmpl.Name, PaperWidth: tmpl.PaperWidth, PaperHeight: tmpl.PaperHeight,
			MarginTop: tmpl.MarginTop, MarginBottom: tmpl.MarginBottom,
			MarginLeft: tmpl.MarginLeft, MarginRight: tmpl.MarginRight,
		},
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// LoadProjectJSON reads a JSON project and applies only known fields like Python does.
func LoadProjectJSON(path string) (string, WriteParams, PaperTemplate, error) {
	p := DefaultWriteParams()
	var tmpl PaperTemplate
	data, err := os.ReadFile(path)
	if err != nil {
		return "", p, tmpl, err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return "", p, tmpl, err
	}
	text := ""
	if t, ok := raw["text"]; ok {
		_ = json.Unmarshal(t, &text)
	}
	if tplRaw, ok := raw["template"]; ok {
		var pt ProjectTemplate
		if json.Unmarshal(tplRaw, &pt) == nil {
			tmpl = PaperTemplate{
				Name: pt.Name, PaperWidth: pt.PaperWidth, PaperHeight: pt.PaperHeight,
				MarginTop: pt.MarginTop, MarginBottom: pt.MarginBottom,
				MarginLeft: pt.MarginLeft, MarginRight: pt.MarginRight,
				TemplateType: "lined", PageCount: 1,
			}
			if tmpl.Name == "" {
				tmpl.Name = "自定义"
			}
		}
	}
	if prmRaw, ok := raw["params"]; ok {
		if json.Unmarshal(prmRaw, &p) == nil && p.PunctSettings.Rules == nil {
			p.PunctSettings.Rules = DefaultPunctRules()
		}
	}
	return text, p, tmpl, nil
}

// FormatGCodeFile mirrors exporters.export_gcode (grbl / marlin wrappers).
func FormatGCodeFile(lines []string, format string) string {
	var b strings.Builder
	if format == "marlin" {
		b.WriteString("; Marlin GCode\n")
		b.WriteString("G28 ; Home all axes\n")
	} else {
		b.WriteString("; GRBL GCode\n")
	}
	for _, l := range lines {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	return b.String()
}
