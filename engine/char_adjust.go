package engine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// CharAdjustFile is the on-disk shape of %APPDATA%/Write_robot/font.json.
type CharAdjustFile struct {
	Entries map[string]*CharAdjustment `json:"entries"`
}

// LoadCharAdjustments reads font.json written by the Python app.
func LoadCharAdjustments(path string) map[string]*CharAdjustment {
	out := map[string]*CharAdjustment{}
	data, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	var f CharAdjustFile
	if json.Unmarshal(data, &f) != nil || f.Entries == nil {
		return out
	}
	for k, v := range f.Entries {
		if v == nil {
			continue
		}
		cp := *v
		if cp.Char == "" {
			cp.Char = k
		}
		if cp.ScaleX == 0 {
			cp.ScaleX = 1.0
		}
		if cp.ScaleY == 0 {
			cp.ScaleY = 1.0
		}
		out[k] = &cp
	}
	return out
}

// SaveCharAdjustments writes font.json in Python-compatible format.
func SaveCharAdjustments(path string, entries map[string]*CharAdjustment) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	norm := make(map[string]*CharAdjustment, len(entries))
	for k, v := range entries {
		cp := *v
		if cp.Char == "" {
			cp.Char = k
		}
		norm[k] = &cp
	}
	data, err := json.MarshalIndent(CharAdjustFile{Entries: norm}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// AdjustmentsForEngine mirrors MainWindow._sync_adjustments_to_engine:
// font override resolves through loaded fonts by name; font_size only applies
// when "unified font size" is turned off.
func AdjustmentsForEngine(entries map[string]*CharAdjustment, loaded map[string]*FontData, unified bool) map[string]*CharAdjustment {
	out := make(map[string]*CharAdjustment, len(entries))
	for ch, e := range entries {
		if e == nil {
			continue
		}
		adj := &CharAdjustment{
			Char: ch, ScaleX: 1.0, ScaleY: 1.0,
			Rotation: e.Rotation, OffsetX: e.OffsetX, OffsetY: e.OffsetY,
		}
		if e.FontName != "" {
			if fd, ok := loaded[e.FontName]; ok && fd != nil {
				adj.FontName = e.FontName
				adj.FontPath = e.FontPath
			}
		}
		if !unified && e.FontSize > 0 {
			adj.FontSize = e.FontSize
		}
		out[ch] = adj
	}
	return out
}

// PunctSimilar mirrors missing_chars_dialog._PUNCT_SIMILAR.
var PunctSimilar = map[string][]string{
	"。": {".", "．"},
	"，": {","},
	"！": {"!"},
	"？": {"?"},
	"：": {":"},
	"；": {";"},
	"“": {"\"", "”"},
	"”": {"\"", "“"},
	"‘": {"'", "’"},
	"’": {"'", "‘"},
	"\"": {"“", "”"},
	"'":  {"‘", "’"},
	"…": {"..."},
	"～": {"~"},
	"—": {"-"},
	"、": {",", "，"},
	".": {"。", "．"},
	",": {"，"},
	"!": {"！"},
	"?": {"？"},
	":": {"："},
	";": {"；"},
	"~": {"～"},
	"-": {"—"},
	"．": {".", "。"},
}

// MissingChar describes one character absent from every loaded font.
type MissingChar struct {
	Char           string   `json:"char"`
	CodePoint      int      `json:"code_point"`
	IsPunct        bool     `json:"is_punct"`
	AvailableFonts []string `json:"available_fonts"`
	SimilarPuncts  []string `json:"similar_puncts"`
}

// ScanMissingChars mirrors MissingCharsDialog._scan_missing.
// mainFont supplies the primary repertoire; extraFonts are the loaded fonts
// (including mix fonts) that may provide fallbacks.
func ScanMissingChars(text string, mainFont *FontData, extraFonts map[string]*FontData) []MissingChar {
	if mainFont == nil {
		return nil
	}
	allChars := map[rune]bool{}
	for cp := range mainFont.Chars {
		allChars[cp] = true
	}
	for _, fd := range extraFonts {
		if fd == nil || fd == mainFont {
			continue
		}
		for cp := range fd.Chars {
			allChars[cp] = true
		}
	}
	seen := map[rune]bool{}
	var out []MissingChar
	for _, ch := range text {
		if unicode.IsSpace(ch) || seen[ch] {
			continue
		}
		seen[ch] = true
		if allChars[ch] {
			continue
		}
		mc := MissingChar{Char: string(ch), CodePoint: int(ch), IsPunct: unicode.IsPunct(ch)}
		for name, fd := range extraFonts {
			if fd == nil || fd == mainFont {
				continue
			}
			if _, ok := fd.Chars[ch]; ok {
				mc.AvailableFonts = append(mc.AvailableFonts, name)
			}
		}
		sort.Strings(mc.AvailableFonts)
		if mc.IsPunct {
			for _, cand := range PunctSimilar[string(ch)] {
				if cand == string(ch) {
					continue
				}
				found := false
				for _, cr := range cand {
					if _, ok := mainFont.Chars[cr]; ok {
						found = true
					}
				}
				if found {
					mc.SimilarPuncts = append(mc.SimilarPuncts, cand)
				}
			}
		}
		out = append(out, mc)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Char < out[j].Char })
	return out
}

// ApplySubstitutions replaces punctuation in text using the dialog mapping.
func ApplySubstitutions(text string, subs map[string]string) string {
	if len(subs) == 0 {
		return text
	}
	// Deterministic order by key for reproducibility.
	keys := make([]string, 0, len(subs))
	for k := range subs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := text
	for _, k := range keys {
		out = strings.ReplaceAll(out, k, subs[k])
	}
	return out
}
