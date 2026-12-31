package engine

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// FontMixConfig mirrors models.font_mix_entry.FontMixEntry for setting.ini.
type FontMixConfig struct {
	FontName       string  `json:"font_name"`
	FontPath       string  `json:"font_path"`
	Ratio          int     `json:"ratio"`
	IndividualSize float64 `json:"individual_size"`
}

// Settings is the persisted application state, compatible with setting.ini.
type Settings struct {
	WriteParams  WriteParams `json:"write_params"`
	TemplateName string      `json:"template_name"`
	PresetName   string      `json:"preset_name"`
	Axis         AxisConfig  `json:"axis_config"`
	FontPaths    []string    `json:"font_paths"`
	FontMix      []FontMixConfig `json:"font_mix"`
	RenderLog    bool        `json:"rendering_log"`
	AutoSaveLog  bool        `json:"auto_save_log"`
	VerticalAlignment int    `json:"vertical_alignment"`
	AutoDeleteBlankPages bool `json:"auto_delete_blank_pages"`
	AutoSetOrigin        bool `json:"auto_set_origin"`
	SameOriginForRotation bool `json:"same_origin_for_rotation"`
	// FinishAction controls the pen after a write job completes:
	// "home" returns to the device origin (G0 Z0 + G0 X0 Y0), "stay" leaves it.
	FinishAction string `json:"finish_action"`
}

// DefaultSettings returns factory settings.
func DefaultSettings() Settings {
	return Settings{
		WriteParams: DefaultWriteParams(),
		TemplateName: "横线本 10mm",
		Axis: DefaultAxisConfig(),
		AutoDeleteBlankPages: true,
		FinishAction: "home",
	}
}

// AppDir is the portable application root: the folder containing the exe.
// WR_APP_DIR can override it in tests; production never writes outside the exe folder.
func AppDir() string {
	if d := os.Getenv("WR_APP_DIR"); d != "" {
		return d
	}
	exe, err := os.Executable()
	if err != nil {
		wd, _ := os.Getwd()
		return wd
	}
	return filepath.Dir(exe)
}

// FontsDir is the portable font folder (<exe>/font).
func FontsDir() string { return filepath.Join(AppDir(), "font") }

// StorePath is the portable SQLite database (<exe>/write_robot.db).
func StorePath() string { return filepath.Join(AppDir(), "write_robot.db") }

// SettingsPath is the portable INI file (<exe>/setting.ini).
func SettingsPath() string { return filepath.Join(AppDir(), "setting.ini") }

// CharAdjustPath is the portable per-character adjustment file (<exe>/font.json).
func CharAdjustPath() string { return filepath.Join(AppDir(), "font.json") }

// CharSizesPath stores Word-style per-offset font sizes (<exe>/char_sizes.json).
func CharSizesPath() string { return filepath.Join(AppDir(), "char_sizes.json") }

// LoadCharSizes reads per-offset font sizes from a JSON object.
func LoadCharSizes(path string) map[int]float64 {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var m map[int]float64
	if json.Unmarshal(b, &m) != nil {
		return nil
	}
	return m
}

// SaveCharSizes writes per-offset font sizes to a JSON object.
func SaveCharSizes(path string, sizes map[int]float64) error {
	if sizes == nil {
		sizes = map[int]float64{}
	}
	b, err := json.Marshal(sizes)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0644)
}

func parseBool(s string) bool {
	v := strings.ToLower(strings.TrimSpace(s))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func readINI(path string) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return out, err
	}
	defer f.Close()
	section := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
			if _, ok := out[section]; !ok {
				out[section] = map[string]string{}
			}
			continue
		}
		if idx := strings.Index(line, "="); idx > 0 && section != "" {
			out[section][strings.TrimSpace(line[:idx])] = strings.TrimSpace(line[idx+1:])
		}
	}
	return out, sc.Err()
}

func getFloat(m map[string]string, key string, dst *float64) {
	if v, ok := m[key]; ok {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			*dst = f
		}
	}
}
func getInt(m map[string]string, key string, dst *int) {
	if v, ok := m[key]; ok {
		if i, err := strconv.Atoi(strings.Split(v, ".")[0]); err == nil {
			*dst = i
		}
	}
}
func getBool(m map[string]string, key string, dst *bool) {
	if v, ok := m[key]; ok {
		*dst = parseBool(v)
	}
}
func getStr(m map[string]string, key string, dst *string) {
	if v, ok := m[key]; ok {
		*dst = v
	}
}

// LoadSettings reads setting.ini (Python configparser compatible).
func LoadSettings(path string) (Settings, error) {
	s := DefaultSettings()
	ini, err := readINI(path)
	if err != nil {
		return s, err
	}
	wp := ini["WriteParams"]
	getInt(wp, "speed", &s.WriteParams.Speed)
	getFloat(wp, "pen_down_z", &s.WriteParams.PenDownZ)
	getFloat(wp, "pen_up_z", &s.WriteParams.PenUpZ)
	getInt(wp, "z_speed", &s.WriteParams.ZSpeed)
	getBool(wp, "z_speed_enabled", &s.WriteParams.ZSpeedEnabled)
	getFloat(wp, "font_size", &s.WriteParams.FontSize)
	getFloat(wp, "line_spacing", &s.WriteParams.LineSpacing)
	getFloat(wp, "char_spacing", &s.WriteParams.CharSpacing)
	getFloat(wp, "tilt_angle_min", &s.WriteParams.TiltAngleMin)
	getFloat(wp, "tilt_angle_max", &s.WriteParams.TiltAngleMax)
	getBool(wp, "rotate_180", &s.WriteParams.Rotate180)
	getBool(wp, "rotate_odd_pages", &s.WriteParams.RotateOddPages)
	getBool(wp, "rotate_even_pages", &s.WriteParams.RotateEvenPages)
	lp := ini["LayoutParams"]
	getFloat(lp, "cn_char_spacing_min", &s.WriteParams.Layout.CNCharSpacingMin)
	getFloat(lp, "cn_char_spacing_max", &s.WriteParams.Layout.CNCharSpacingMax)
	getFloat(lp, "en_char_spacing_min", &s.WriteParams.Layout.ENCharSpacingMin)
	getFloat(lp, "en_char_spacing_max", &s.WriteParams.Layout.ENCharSpacingMax)
	getFloat(lp, "cn_space_width_min", &s.WriteParams.Layout.CNSpaceWidthMin)
	getFloat(lp, "cn_space_width_max", &s.WriteParams.Layout.CNSpaceWidthMax)
	getFloat(lp, "en_space_width_min", &s.WriteParams.Layout.ENSpaceWidthMin)
	getFloat(lp, "en_space_width_max", &s.WriteParams.Layout.ENSpaceWidthMax)
	getFloat(lp, "tab_width_min", &s.WriteParams.Layout.TabWidthMin)
	getFloat(lp, "tab_width_max", &s.WriteParams.Layout.TabWidthMax)
	getFloat(lp, "first_line_indent", &s.WriteParams.Layout.FirstLineIndent)
	getBool(lp, "first_line_indent_enabled", &s.WriteParams.Layout.FirstLineIndentEnabled)
	getFloat(lp, "vertical_offset_min", &s.WriteParams.Layout.VerticalOffsetMin)
	getFloat(lp, "vertical_offset_max", &s.WriteParams.Layout.VerticalOffsetMax)
	getBool(lp, "smart_offset_enabled", &s.WriteParams.Layout.SmartOffsetEnabled)
	getStr(lp, "path_mode", &s.WriteParams.Layout.PathMode)
	getBool(lp, "first_char_no_align", &s.WriteParams.Layout.FirstCharNoAlign)
	getFloat(lp, "first_char_offset_min", &s.WriteParams.Layout.FirstCharOffsetMin)
	getFloat(lp, "first_char_offset_max", &s.WriteParams.Layout.FirstCharOffsetMax)
	dp := ini["DeformParams"]
	getBool(dp, "basic_deform_enabled", &s.WriteParams.Deform.BasicDeformEnabled)
	getFloat(dp, "char_fat_thin", &s.WriteParams.Deform.CharFatThin)
	getFloat(dp, "char_tall_short", &s.WriteParams.Deform.CharTallShort)
	getFloat(dp, "char_rotation", &s.WriteParams.Deform.CharRotation)
	getFloat(dp, "stroke_deform", &s.WriteParams.Deform.StrokeDeform)
	getBool(dp, "random_remove_tail", &s.WriteParams.Deform.RandomRemoveTail)
	getBool(dp, "shape_deform_enabled", &s.WriteParams.Deform.ShapeDeformEnabled)
	getInt(dp, "shape_deform_level", &s.WriteParams.Deform.ShapeDeformLevel)
	app := ini["App"]
	getStr(app, "template_name", &s.TemplateName)
	getStr(app, "preset_name", &s.PresetName)
	getStr(app, "axis_up", &s.Axis.Up)
	getStr(app, "axis_right", &s.Axis.Right)
	getBool(app, "axis_invert_z", &s.Axis.InvertZ)
	getBool(app, "rendering_log", &s.RenderLog)
	getBool(app, "auto_save_log", &s.AutoSaveLog)
	getInt(app, "vertical_alignment", &s.VerticalAlignment)
	getBool(app, "auto_delete_blank_pages", &s.AutoDeleteBlankPages)
	getBool(app, "auto_set_origin", &s.AutoSetOrigin)
	getBool(app, "same_origin_for_rotation", &s.SameOriginForRotation)
	getStr(app, "finish_action", &s.FinishAction)
	if s.FinishAction != "stay" {
		s.FinishAction = "home"
	}
	if raw, ok := app["font_mix"]; ok {
		var entries []FontMixConfig
		if json.Unmarshal([]byte(raw), &entries) == nil {
			s.FontMix = entries
			for _, e := range entries {
				if e.FontPath != "" && !containsString(s.FontPaths, e.FontPath) {
					s.FontPaths = append(s.FontPaths, e.FontPath)
				}
			}
		}
	}
	if raw, ok := app["punct_settings"]; ok && raw != "" {
		var rules map[string]PunctRule
		if json.Unmarshal([]byte(raw), &rules) == nil && len(rules) > 0 {
			// One-time migration from the old 0.3/0.4/0.5 default scales to 1.0.
			if app["punct_scale_default_1"] != "1" {
				for ch, rule := range rules {
					rule.Scale = 1.0
					rules[ch] = rule
				}
			}
			s.WriteParams.PunctSettings.Rules = rules
		}
	}
	// Legacy single-font settings: font_name.
	if len(s.FontMix) == 0 {
		if fn, ok := app["font_name"]; ok && fn != "" {
			s.FontMix = []FontMixConfig{{FontName: fn, Ratio: 100}}
		}
	}
	return s, nil
}

func containsString(ss []string, v string) bool {
	for _, x := range ss {
		if x == v {
			return true
		}
	}
	return false
}

// SaveSettings writes setting.ini in Python configparser-compatible format.
func SaveSettings(path string, s Settings) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	wp := s.WriteParams
	lp := wp.Layout
	dp := wp.Deform
	sections := []struct {
		name string
		kv   [][2]string
	}{
		{"WriteParams", [][2]string{
			{"speed", fmt.Sprintf("%d", wp.Speed)},
			{"pen_down_z", fmt.Sprintf("%g", wp.PenDownZ)},
			{"pen_up_z", fmt.Sprintf("%g", wp.PenUpZ)},
			{"z_speed", fmt.Sprintf("%d", wp.ZSpeed)},
			{"z_speed_enabled", fmt.Sprintf("%t", wp.ZSpeedEnabled)},
			{"font_size", fmt.Sprintf("%g", wp.FontSize)},
			{"line_spacing", fmt.Sprintf("%g", wp.LineSpacing)},
			{"char_spacing", fmt.Sprintf("%g", wp.CharSpacing)},
			{"tilt_angle_min", fmt.Sprintf("%g", wp.TiltAngleMin)},
			{"tilt_angle_max", fmt.Sprintf("%g", wp.TiltAngleMax)},
			{"rotate_180", fmt.Sprintf("%t", wp.Rotate180)},
			{"rotate_odd_pages", fmt.Sprintf("%t", wp.RotateOddPages)},
			{"rotate_even_pages", fmt.Sprintf("%t", wp.RotateEvenPages)},
		}},
		{"LayoutParams", [][2]string{
			{"cn_char_spacing_min", fmt.Sprintf("%g", lp.CNCharSpacingMin)},
			{"cn_char_spacing_max", fmt.Sprintf("%g", lp.CNCharSpacingMax)},
			{"en_char_spacing_min", fmt.Sprintf("%g", lp.ENCharSpacingMin)},
			{"en_char_spacing_max", fmt.Sprintf("%g", lp.ENCharSpacingMax)},
			{"cn_space_width_min", fmt.Sprintf("%g", lp.CNSpaceWidthMin)},
			{"cn_space_width_max", fmt.Sprintf("%g", lp.CNSpaceWidthMax)},
			{"en_space_width_min", fmt.Sprintf("%g", lp.ENSpaceWidthMin)},
			{"en_space_width_max", fmt.Sprintf("%g", lp.ENSpaceWidthMax)},
			{"tab_width_min", fmt.Sprintf("%g", lp.TabWidthMin)},
			{"tab_width_max", fmt.Sprintf("%g", lp.TabWidthMax)},
			{"first_line_indent", fmt.Sprintf("%g", lp.FirstLineIndent)},
			{"first_line_indent_enabled", fmt.Sprintf("%t", lp.FirstLineIndentEnabled)},
			{"vertical_offset_min", fmt.Sprintf("%g", lp.VerticalOffsetMin)},
			{"vertical_offset_max", fmt.Sprintf("%g", lp.VerticalOffsetMax)},
			{"smart_offset_enabled", fmt.Sprintf("%t", lp.SmartOffsetEnabled)},
			{"path_mode", lp.PathMode},
			{"first_char_no_align", fmt.Sprintf("%t", lp.FirstCharNoAlign)},
			{"first_char_offset_min", fmt.Sprintf("%g", lp.FirstCharOffsetMin)},
			{"first_char_offset_max", fmt.Sprintf("%g", lp.FirstCharOffsetMax)},
		}},
		{"DeformParams", [][2]string{
			{"basic_deform_enabled", fmt.Sprintf("%t", dp.BasicDeformEnabled)},
			{"char_fat_thin", fmt.Sprintf("%g", dp.CharFatThin)},
			{"char_tall_short", fmt.Sprintf("%g", dp.CharTallShort)},
			{"char_rotation", fmt.Sprintf("%g", dp.CharRotation)},
			{"stroke_deform", fmt.Sprintf("%g", dp.StrokeDeform)},
			{"random_remove_tail", fmt.Sprintf("%t", dp.RandomRemoveTail)},
			{"shape_deform_enabled", fmt.Sprintf("%t", dp.ShapeDeformEnabled)},
			{"shape_deform_level", fmt.Sprintf("%d", dp.ShapeDeformLevel)},
		}},
		{"App", [][2]string{
			{"template_name", s.TemplateName},
			{"preset_name", s.PresetName},
			{"axis_up", s.Axis.Up},
			{"axis_right", s.Axis.Right},
			{"axis_invert_z", fmt.Sprintf("%t", s.Axis.InvertZ)},
			{"rendering_log", fmt.Sprintf("%t", s.RenderLog)},
			{"auto_save_log", fmt.Sprintf("%t", s.AutoSaveLog)},
			{"vertical_alignment", fmt.Sprintf("%d", s.VerticalAlignment)},
			{"auto_delete_blank_pages", fmt.Sprintf("%t", s.AutoDeleteBlankPages)},
			{"auto_set_origin", fmt.Sprintf("%t", s.AutoSetOrigin)},
			{"same_origin_for_rotation", fmt.Sprintf("%t", s.SameOriginForRotation)},
			{"finish_action", s.FinishAction},
		}},
	}
	if len(s.WriteParams.PunctSettings.Rules) > 0 {
		if raw, err := json.Marshal(s.WriteParams.PunctSettings.Rules); err == nil {
			sections[3].kv = append(sections[3].kv, [2]string{"punct_settings", string(raw)})
		}
		sections[3].kv = append(sections[3].kv, [2]string{"punct_scale_default_1", "1"})
	}
	if len(s.FontMix) > 0 {
		if raw, err := json.Marshal(s.FontMix); err == nil {
			sections[3].kv = append(sections[3].kv, [2]string{"font_mix", string(raw)})
		}
	} else if len(s.FontPaths) > 0 {
		entries := make([]FontMixConfig, 0, len(s.FontPaths))
		for _, p := range s.FontPaths {
			entries = append(entries, FontMixConfig{FontPath: p, Ratio: 100})
		}
		if raw, err := json.Marshal(entries); err == nil {
			sections[3].kv = append(sections[3].kv, [2]string{"font_mix", string(raw)})
		}
	}
	var b strings.Builder
	for _, sec := range sections {
		fmt.Fprintf(&b, "[%s]\n", sec.name)
		for _, kv := range sec.kv {
			fmt.Fprintf(&b, "%s = %s\n", kv[0], kv[1])
		}
		b.WriteString("\n")
	}
	return os.WriteFile(path, []byte(b.String()), 0644)
}

// CharAlignPath stores per-selection vertical/distributed alignment (<exe>/char_align.json).
func CharAlignPath() string { return filepath.Join(AppDir(), "char_align.json") }

// CharAlignState is the persisted alignment state keyed by original-text rune offsets.
type CharAlignState struct {
	VAligns    map[int]int `json:"valigns"`
	Distribute [][2]int    `json:"distribute"`
}

func LoadCharAlign(path string) CharAlignState {
	var st CharAlignState
	b, err := os.ReadFile(path)
	if err == nil {
		_ = json.Unmarshal(b, &st)
	}
	if st.VAligns == nil {
		st.VAligns = map[int]int{}
	}
	return st
}

func SaveCharAlign(path string, st CharAlignState) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0644)
}
