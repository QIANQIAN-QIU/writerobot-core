package engine

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// QQ TEA key used by Kuixiang .gfont metadata.
var teaKey = [16]byte{1, 9, 8, 9, 0, 8, 2, 6, 1, 9, 9, 2, 0, 8, 2, 8}

const (
	PathMoveTo  = 0
	PathLineTo  = 1
	PathCurveTo = 2
)

// StrokePoint is a single glyph coordinate in font units.
type StrokePoint struct{ X, Y float64 }

// Stroke is an ordered polyline (or a pen-up travel path).
type Stroke struct {
	Points  []StrokePoint
	PenDown bool
}

// StrokeChar holds all strokes belonging to one Unicode code point.
type StrokeChar struct {
	Unicode       rune
	AdvanceWidth  float64
	Strokes       []Stroke
}

// StrokeFont is a parsed .gfont file.
type StrokeFont struct {
	Name     string
	EmSize   float64
	Baseline float64
	Version  int
	Chars    map[rune]*StrokeChar
}

func teaDecryptBlock(v0, v1 uint32, k [4]uint32) (uint32, uint32) {
	delta := uint32(0x9E3779B9)
	total := delta * 16
	for i := 0; i < 16; i++ {
		v1 -= ((v0 << 4) + k[2]) ^ (v0 + total) ^ ((v0 >> 5) + k[3])
		v0 -= ((v1 << 4) + k[0]) ^ (v1 + total) ^ ((v1 >> 5) + k[1])
		total -= delta
	}
	return v0, v1
}

func teaEncryptBlock(v0, v1 uint32, k [4]uint32) (uint32, uint32) {
	delta := uint32(0x9E3779B9)
	var total uint32
	for i := 0; i < 16; i++ {
		total += delta
		v0 += ((v1 << 4) + k[0]) ^ (v1 + total) ^ ((v1 >> 5) + k[1])
		v1 += ((v0 << 4) + k[2]) ^ (v0 + total) ^ ((v0 >> 5) + k[3])
	}
	return v0, v1
}

func teaKeys() [4]uint32 {
	return [4]uint32{
		binary.BigEndian.Uint32(teaKey[0:4]),
		binary.BigEndian.Uint32(teaKey[4:8]),
		binary.BigEndian.Uint32(teaKey[8:12]),
		binary.BigEndian.Uint32(teaKey[12:16]),
	}
}

// QQTEADecrypt decrypts 16-round TEA in CBC mode with big-endian blocks.
func QQTEADecrypt(data []byte) ([]byte, error) {
	if len(data) < 12 || len(data)%8 != 0 {
		return nil, fmt.Errorf("invalid encrypted data length: %d", len(data))
	}
	k := teaKeys()
	out := make([]byte, 0, len(data))
	var prev0, prev1 uint32
	for i := 0; i < len(data); i += 8 {
		b0 := binary.BigEndian.Uint32(data[i : i+4])
		b1 := binary.BigEndian.Uint32(data[i+4 : i+8])
		v0, v1 := teaDecryptBlock(b0, b1, k)
		if i > 0 {
			v0 ^= prev0
			v1 ^= prev1
		}
		prev0, prev1 = b0, b1
		var buf [8]byte
		binary.BigEndian.PutUint32(buf[0:4], v0)
		binary.BigEndian.PutUint32(buf[4:8], v1)
		out = append(out, buf[:]...)
	}
	padLen := int(out[0] & 0x7F)
	if padLen+1 > len(out) {
		return nil, fmt.Errorf("invalid TEA padding")
	}
	for i := 1; i < padLen+1; i++ {
		if out[i] != 0 {
			return nil, fmt.Errorf("invalid padding in decrypted data")
		}
	}
	return out[1+padLen:], nil
}

// QQTEAEncrypt is the inverse of QQTEADecrypt, used to write .gfont files.
func QQTEAEncrypt(data []byte) []byte {
	padLen := (8 - (len(data)+1)%8) % 8
	plain := make([]byte, 1+padLen+len(data))
	plain[0] = byte(padLen)
	copy(plain[1+padLen:], data)
	k := teaKeys()
	out := make([]byte, len(plain))
	var prev0, prev1 uint32
	for i := 0; i < len(plain); i += 8 {
		v0 := binary.BigEndian.Uint32(plain[i:i+4]) ^ prev0
		v1 := binary.BigEndian.Uint32(plain[i+4:i+8]) ^ prev1
		c0, c1 := teaEncryptBlock(v0, v1, k)
		binary.BigEndian.PutUint32(out[i:i+4], c0)
		binary.BigEndian.PutUint32(out[i+4:i+8], c1)
		prev0, prev1 = c0, c1
	}
	return out
}

func readJavaUTF(data []byte, offset int) (string, int, error) {
	if offset+2 > len(data) {
		return "", offset, fmt.Errorf("unexpected EOF reading UTF length")
	}
	l := int(binary.BigEndian.Uint16(data[offset : offset+2]))
	offset += 2
	if offset+l > len(data) {
		return "", offset, fmt.Errorf("unexpected EOF reading UTF payload")
	}
	return string(data[offset : offset+l]), offset + l, nil
}

func writeJavaUTF(buf *bytes.Buffer, s string) {
	b := []byte(s)
	_ = binary.Write(buf, binary.BigEndian, uint16(len(b)))
	buf.Write(b)
}

func parseEntryName(name string, version int) (rune, error) {
	if version < 3 {
		for _, r := range name {
			return r, nil
		}
		return 0, fmt.Errorf("empty entry name")
	}
	parts := strings.Split(name, "_")
	v, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, err
	}
	return rune(v), nil
}

func coordsToStroke(coords []float64, types []byte) *Stroke {
	points := make([]StrokePoint, 0, len(types))
	ci := 0
	for _, t := range types {
		switch t {
		case PathMoveTo, PathLineTo:
			if ci+2 > len(coords) {
				return nil
			}
			points = append(points, StrokePoint{X: coords[ci], Y: coords[ci+1]})
			ci += 2
		case PathCurveTo:
			if ci+6 > len(coords) || len(points) == 0 {
				return nil
			}
			c1x, c1y := coords[ci], coords[ci+1]
			c2x, c2y := coords[ci+2], coords[ci+3]
			ex, ey := coords[ci+4], coords[ci+5]
			ci += 6
			sx, sy := points[len(points)-1].X, points[len(points)-1].Y
			const segs = 8
			for i := 1; i <= segs; i++ {
				t := float64(i) / segs
				t2, t3 := t*t, t*t*t
				mt := 1 - t
				mt2, mt3 := mt*mt, mt*mt*mt
				x := mt3*sx + 3*mt2*t*c1x + 3*mt*t2*c2x + t3*ex
				y := mt3*sy + 3*mt2*t*c1y + 3*mt*t2*c2y + t3*ey
				points = append(points, StrokePoint{X: x, Y: y})
			}
		default:
			return nil
		}
	}
	if len(points) == 0 {
		return nil
	}
	return &Stroke{Points: points, PenDown: true}
}

func parseCharEntry(data []byte, version int) (rune, []Stroke, error) {
	var cp rune
	offset := 0
	if version <= 7 {
		if len(data) < 2 {
			return 0, nil, fmt.Errorf("short char entry")
		}
		cp = rune(binary.BigEndian.Uint16(data[0:2]))
		offset = 2
	} else {
		s, n, err := readJavaUTF(data, offset)
		if err != nil {
			return 0, nil, err
		}
		offset = n
		for _, r := range s {
			cp = r
			break
		}
	}
	var strokes []Stroke
	for offset+4 <= len(data) {
		pathSize := int(int32(binary.BigEndian.Uint32(data[offset : offset+4])))
		offset += 4
		if pathSize < 0 || pathSize >= 10000 || offset+pathSize*4 > len(data) {
			break
		}
		coords := make([]float64, pathSize)
		for i := 0; i < pathSize; i++ {
			bits := binary.BigEndian.Uint32(data[offset : offset+4])
			coords[i] = float64(math.Float32frombits(bits))
			offset += 4
		}
		if offset+4 > len(data) {
			break
		}
		typeSize := int(int32(binary.BigEndian.Uint32(data[offset : offset+4])))
		offset += 4
		if typeSize < 0 || typeSize >= 10000 || offset+typeSize > len(data) {
			break
		}
		types := data[offset : offset+typeSize]
		offset += typeSize
		if st := coordsToStroke(coords, types); st != nil {
			strokes = append(strokes, *st)
		}
	}
	return cp, strokes, nil
}

func parseMetadata(data []byte, version int) (string, float64, int, int, error) {
	offset := 0
	name, off, err := readJavaUTF(data, offset)
	if err != nil {
		return "", 0, 0, 0, err
	}
	offset = off
	if offset+4 > len(data) {
		return "", 0, 0, 0, fmt.Errorf("short metadata")
	}
	offset += 4 // lib_type
	_, offset, err = readJavaUTF(data, offset) // author
	if err != nil {
		return "", 0, 0, 0, err
	}
	_, offset, err = readJavaUTF(data, offset) // identifier
	if err != nil {
		return "", 0, 0, 0, err
	}
	_, offset, err = readJavaUTF(data, offset) // description
	if err != nil {
		return "", 0, 0, 0, err
	}
	if offset+8 > len(data) {
		return "", 0, 0, 0, fmt.Errorf("short metadata numbers")
	}
	em := int(int32(binary.BigEndian.Uint32(data[offset : offset+4])))
	offset += 4
	charCount := int(int32(binary.BigEndian.Uint32(data[offset : offset+4])))
	offset += 4
	if em <= 0 {
		em = 300
	}
	if version >= 2 && offset+2 <= len(data) {
		if _, n, err := readJavaUTF(data, offset); err == nil {
			offset = n
		}
	}
	if version >= 4 && offset+2 <= len(data) {
		skip := int(binary.BigEndian.Uint16(data[offset : offset+2]))
		if offset+2+skip <= len(data) {
			offset += 2 + skip
		}
	}
	if version >= 7 && offset+2 <= len(data) {
		if _, n, err := readJavaUTF(data, offset); err == nil {
			offset = n
		}
	}
	return name, float64(em), charCount, offset, nil
}

func skipPreviewChar(data []byte, offset int, version int) int {
	if version <= 7 {
		offset += 2
	} else {
		if offset+2 > len(data) {
			return len(data)
		}
		l := int(binary.BigEndian.Uint16(data[offset : offset+2]))
		offset += 2 + l
	}
	if offset+4 > len(data) {
		return len(data)
	}
	pathSize := int(int32(binary.BigEndian.Uint32(data[offset : offset+4])))
	offset += 4 + pathSize*4
	if offset+4 > len(data) {
		return len(data)
	}
	typeSize := int(int32(binary.BigEndian.Uint32(data[offset : offset+4])))
	return offset + 4 + typeSize
}

// ParseGFont parses a Kuixiang .gfont byte slice (versions 1..8).
func ParseGFont(data []byte, path string) (*StrokeFont, error) {
	if len(data) < 4 {
		return nil, fmt.Errorf("gfont文件过短")
	}
	version := int(int32(binary.BigEndian.Uint32(data[0:4])))
	if version < 1 || version > 8 {
		return nil, fmt.Errorf("不支持的gfont版本: %d", version)
	}
	offset := 4
	name := ""
	emSize := 300.0
	if version >= 5 {
		if offset+4 > len(data) {
			return nil, fmt.Errorf("short encrypted metadata length")
		}
		encLen := int(int32(binary.BigEndian.Uint32(data[offset : offset+4])))
		offset += 4
		if offset+encLen > len(data) {
			return nil, fmt.Errorf("short encrypted metadata")
		}
		dec, err := QQTEADecrypt(data[offset : offset+encLen])
		offset += encLen
		if err == nil {
			name, emSize, _, _, _ = parseMetadata(dec, version)
		}
	} else {
		if n, em, _, consumed, err := parseMetadata(data[offset:], version); err == nil {
			name, emSize, offset = n, em, offset+consumed
		}
	}
	// Skip preview characters (at most 30).
	func() {
		defer func() { _ = recover() }()
		if offset+4 <= len(data) {
			count := int(int32(binary.BigEndian.Uint32(data[offset : offset+4])))
			if count >= 0 && count <= 30 {
				offset += 4
				for i := 0; i < count; i++ {
					offset = skipPreviewChar(data, offset, version)
				}
			}
		}
	}()
	pk := bytes.Index(data[offset:], []byte{'P', 'K', 3, 4})
	if pk < 0 {
		pk = bytes.Index(data, []byte{'P', 'K', 3, 4})
		if pk < 0 {
			return nil, fmt.Errorf("gfont文件中未找到ZIP数据")
		}
	} else {
		pk += offset
	}
	zr, err := zip.NewReader(bytes.NewReader(data[pk:]), int64(len(data)-pk))
	if err != nil {
		return nil, fmt.Errorf("gfont ZIP数据损坏: %w", err)
	}
	chars := make(map[rune]*StrokeChar, len(zr.File))
	for _, f := range zr.File {
		cp, err := parseEntryName(f.Name, version)
		if err != nil {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		entry, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			continue
		}
		entryCP, strokes, err := parseCharEntry(entry, version)
		if err != nil || len(strokes) == 0 {
			continue
		}
		if version <= 7 {
			cp = entryCP
		}
		chars[cp] = &StrokeChar{Unicode: cp, Strokes: strokes, AdvanceWidth: calcAdvanceWidth(strokes)}
	}
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	return &StrokeFont{
		Name: name, EmSize: emSize, Baseline: emSize * 0.2,
		Version: version, Chars: chars,
	}, nil
}

func calcAdvanceWidth(strokes []Stroke) float64 {
	minX, maxX := math.Inf(1), math.Inf(-1)
	for _, s := range strokes {
		for _, p := range s.Points {
			if p.X < minX {
				minX = p.X
			}
			if p.X > maxX {
				maxX = p.X
			}
		}
	}
	if math.IsInf(minX, 1) || maxX <= minX {
		return 0
	}
	return (maxX - minX) * 1.1
}

// LoadGFontFile loads a .gfont from disk.
func LoadGFontFile(path string) (*StrokeFont, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseGFont(data, path)
}

// WriteGFont serializes a StrokeFont back to .gfont (version 8 by default).
func WriteGFont(font *StrokeFont, version int) ([]byte, error) {
	if version < 1 || version > 8 {
		return nil, fmt.Errorf("unsupported version")
	}
	var meta bytes.Buffer
	writeJavaUTF(&meta, font.Name)
	_ = binary.Write(&meta, binary.BigEndian, int32(0)) // lib_type
	writeJavaUTF(&meta, "")
	writeJavaUTF(&meta, "")
	writeJavaUTF(&meta, "")
	_ = binary.Write(&meta, binary.BigEndian, int32(font.EmSize))
	_ = binary.Write(&meta, binary.BigEndian, int32(len(font.Chars)))
	if version >= 2 {
		writeJavaUTF(&meta, "")
	}
	if version >= 4 {
		_ = binary.Write(&meta, binary.BigEndian, uint16(0))
	}
	if version >= 7 {
		writeJavaUTF(&meta, "")
	}
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	for cp, sc := range font.Chars {
		entryName := string(rune(cp))
		if version >= 3 {
			// Decimal codepoint without leading underscore: parseEntryName splits on "_"
			// and reads parts[0], so a leading "_" would yield an empty first part.
			entryName = fmt.Sprintf("%d", cp)
		}
		w, err := zw.Create(entryName)
		if err != nil {
			return nil, err
		}
		var eb bytes.Buffer
		if version <= 7 {
			_ = binary.Write(&eb, binary.BigEndian, uint16(cp))
		} else {
			writeJavaUTF(&eb, string(rune(cp)))
		}
		// Encode as pathSize + coords + typeSize + types (big-endian).
		var strokeBuf bytes.Buffer
		for _, s := range sc.Strokes {
			if len(s.Points) == 0 {
				continue
			}
			// pathSize is the float32 coordinate count (2 floats per point).
			_ = binary.Write(&strokeBuf, binary.BigEndian, int32(len(s.Points)*2))
			for _, p := range s.Points {
				_ = binary.Write(&strokeBuf, binary.BigEndian, float32(p.X))
				_ = binary.Write(&strokeBuf, binary.BigEndian, float32(p.Y))
			}
			types := make([]byte, len(s.Points))
			for i := range types {
				if i == 0 {
					types[i] = PathMoveTo
				} else {
					types[i] = PathLineTo
				}
			}
			_ = binary.Write(&strokeBuf, binary.BigEndian, int32(len(types)))
			strokeBuf.Write(types)
		}
		_, _ = w.Write(append(eb.Bytes(), strokeBuf.Bytes()...))
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	_ = binary.Write(&out, binary.BigEndian, int32(version))
	if version >= 5 {
		enc := QQTEAEncrypt(meta.Bytes())
		_ = binary.Write(&out, binary.BigEndian, int32(len(enc)))
		out.Write(enc)
	} else {
		out.Write(meta.Bytes())
	}
	out.Write(zbuf.Bytes())
	return out.Bytes(), nil
}
