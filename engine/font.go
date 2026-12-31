package engine

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// CharGlyph is the parsed per-character G-code used for rendering.
type CharGlyph struct {
	AdvanceWidth float64
	GCode        []string
}

// FontData is the engine's font representation, matching FontManager.load_font.
type FontData struct {
	Name                 string
	EmSize               float64
	DefaultAdvanceWidth  float64
	CoordSystem          string
	Chars                map[rune]CharGlyph
	StrokeFont           *StrokeFont
}

var (
	reGX = regexp.MustCompile(`X([-\d.]+)`)
	reGY = regexp.MustCompile(`Y([-\d.]+)`)
)

// LoadFont loads a .gfont file into a FontData.
func LoadFont(path string) (*FontData, error) {
	sf, err := LoadGFontFile(path)
	if err != nil {
		return nil, err
	}
	fd := &FontData{
		Name:                sf.Name,
		EmSize:              sf.EmSize,
		DefaultAdvanceWidth: 600.0,
		CoordSystem:         "center",
		Chars:               make(map[rune]CharGlyph, len(sf.Chars)),
		StrokeFont:          sf,
	}
	if fd.EmSize <= 0 {
		fd.EmSize = 1000.0
	}
	for cp, sc := range sf.Chars {
		lines, width := strokesToGCode(sc)
		if len(lines) > 0 {
			fd.Chars[cp] = CharGlyph{AdvanceWidth: width, GCode: lines}
		}
	}
	return fd, nil
}

func strokesToGCode(sc *StrokeChar) ([]string, float64) {
	var lines []string
	minX, maxX := float64(0), float64(0)
	has := false
	for _, s := range sc.Strokes {
		if len(s.Points) == 0 {
			continue
		}
		p0 := s.Points[0]
		lines = append(lines, fmt.Sprintf("G0 X%.2f Y%.2f", p0.X, p0.Y))
		if !has {
			minX, maxX, has = p0.X, p0.X, true
		} else {
			if p0.X < minX {
				minX = p0.X
			}
			if p0.X > maxX {
				maxX = p0.X
			}
		}
		if s.PenDown {
			for _, p := range s.Points[1:] {
				lines = append(lines, fmt.Sprintf("G1 X%.2f Y%.2f", p.X, p.Y))
				if p.X < minX {
					minX = p.X
				}
				if p.X > maxX {
					maxX = p.X
				}
			}
		}
	}
	if !has {
		return nil, 600.0
	}
	return lines, maxX - minX
}

// GlyphPoints parses a glyph's G-code lines into (points, types).
// types: 0 = moveTo, 1 = lineTo — identical to FontRenderingPipeline._parse_gcode.
type GlyphPoints struct {
	X     []float64
	Y     []float64
	Types []byte
}

func (fd *FontData) Glyph(cp rune) GlyphPoints {
	cg, ok := fd.Chars[cp]
	if !ok {
		return GlyphPoints{}
	}
	var g GlyphPoints
	var prevX, prevY float64
	hasPrev := false
	for _, raw := range cg.GCode {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, ";") {
			continue
		}
		curX, curY := prevX, prevY
		if m := reGX.FindStringSubmatch(line); m != nil {
			curX, _ = strconv.ParseFloat(m[1], 64)
		} else if !hasPrev {
			continue
		}
		if m := reGY.FindStringSubmatch(line); m != nil {
			curY, _ = strconv.ParseFloat(m[1], 64)
		} else if !hasPrev {
			continue
		}
		if strings.HasPrefix(line, "G0") {
			g.Types = append(g.Types, PathMoveTo)
			g.X, g.Y = append(g.X, curX), append(g.Y, curY)
		} else if strings.HasPrefix(line, "G1") {
			g.Types = append(g.Types, PathLineTo)
			g.X, g.Y = append(g.X, curX), append(g.Y, curY)
		}
		prevX, prevY, hasPrev = curX, curY, true
	}
	return g
}

// FontInfo is a lightweight descriptor for the UI font picker.
type FontInfo struct {
	Path     string  `json:"path"`
	Name     string  `json:"name"`
	Version  int     `json:"version"`
	EmSize   float64 `json:"em_size"`
	NumChars int     `json:"num_chars"`
	Valid    bool    `json:"valid"`
	Error    string  `json:"error,omitempty"`
}

// GetFontInfo reads metadata without parsing every glyph.
func GetFontInfo(path string) FontInfo {
	info := FontInfo{Path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		info.Error = err.Error()
		return info
	}
	sf, err := ParseGFont(data, path)
	if err != nil {
		info.Error = err.Error()
		return info
	}
	info.Valid = true
	info.Name = sf.Name
	info.Version = sf.Version
	info.EmSize = sf.EmSize
	info.NumChars = len(sf.Chars)
	return info
}

// GetFontInfoFast reads only the header and encrypted metadata block, skipping
// the ZIP central directory and all glyph bezier decoding. Used by the font
// picker so scanning a directory of multi-megabyte .gfont files stays instant.
func GetFontInfoFast(path string) FontInfo {
	info := FontInfo{Path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		info.Error = err.Error()
		return info
	}
	if len(data) < 4 {
		info.Error = "gfont文件过短"
		return info
	}
	version := int(int32(binary.BigEndian.Uint32(data[0:4])))
	if version < 1 || version > 8 {
		info.Error = fmt.Sprintf("不支持的gfont版本: %d", version)
		return info
	}
	info.Version = version
	name := ""
	em := 300.0
	charCount := 0
	if version >= 5 {
		if len(data) >= 8 {
			encLen := int(int32(binary.BigEndian.Uint32(data[4:8])))
			if encLen > 0 && 8+encLen <= len(data) {
				if dec, derr := QQTEADecrypt(data[8 : 8+encLen]); derr == nil {
					name, em, charCount, _, _ = parseMetadata(dec, version)
				}
			}
		}
	} else {
		name, em, charCount, _, _ = parseMetadata(data[4:], version)
	}
	// Some .gfont files in the wild have undecryptable metadata; Python's
	// GFontLoader falls back to the filename and em=300, then counts ZIP entries.
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		em = 300.0
		if pk := bytes.Index(data, []byte{'P', 'K', 3, 4}); pk >= 0 {
			if zr, zerr := zip.NewReader(bytes.NewReader(data[pk:]), int64(len(data)-pk)); zerr == nil {
				charCount = len(zr.File)
			}
		}
	}
	info.Name = name
	info.EmSize = em
	info.NumChars = charCount
	info.Valid = true
	return info
}
