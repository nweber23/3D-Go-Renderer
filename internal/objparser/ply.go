package objparser

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"scop/internal/mathgl"
)

// plyProperty is one declared column of an element. countType is set for
// list properties only.
type plyProperty struct {
	name, typ, countType string
}

type plyElement struct {
	name  string
	count int
	props []plyProperty
}

// plyReader pulls scalar values out of the body in file order.
type plyReader struct {
	data  []byte
	order binary.ByteOrder // nil for ascii
}

var plySizes = map[string]int{
	"char": 1, "int8": 1, "uchar": 1, "uint8": 1,
	"short": 2, "int16": 2, "ushort": 2, "uint16": 2,
	"int": 4, "int32": 4, "uint": 4, "uint32": 4,
	"float": 4, "float32": 4, "double": 8, "float64": 8,
}

var errPLYShort = fmt.Errorf("objparser: ply: unexpected end of data")

func (r *plyReader) read(typ string) (float64, error) {
	if r.order == nil {
		i := 0
		for i < len(r.data) && isSpace(r.data[i]) {
			i++
		}
		j := i
		for j < len(r.data) && !isSpace(r.data[j]) {
			j++
		}
		if i == j {
			return 0, errPLYShort
		}
		tok := string(r.data[i:j])
		r.data = r.data[j:]
		v, err := strconv.ParseFloat(tok, 64)
		if err != nil {
			return 0, fmt.Errorf("objparser: ply: bad number %q", tok)
		}
		return v, nil
	}

	n := plySizes[typ]
	if len(r.data) < n {
		return 0, errPLYShort
	}
	b := r.data[:n]
	r.data = r.data[n:]
	switch typ {
	case "char", "int8":
		return float64(int8(b[0])), nil
	case "uchar", "uint8":
		return float64(b[0]), nil
	case "short", "int16":
		return float64(int16(r.order.Uint16(b))), nil
	case "ushort", "uint16":
		return float64(r.order.Uint16(b)), nil
	case "int", "int32":
		return float64(int32(r.order.Uint32(b))), nil
	case "uint", "uint32":
		return float64(r.order.Uint32(b)), nil
	case "float", "float32":
		return float64(math.Float32frombits(r.order.Uint32(b))), nil
	default:
		return math.Float64frombits(r.order.Uint64(b)), nil
	}
}

func isSpace(c byte) bool { return c == ' ' || c == '\n' || c == '\r' || c == '\t' }

// parsePLYHeader returns the declared elements and a reader over the body.
func parsePLYHeader(data []byte) ([]plyElement, *plyReader, error) {
	var elements []plyElement
	r := &plyReader{}
	format := ""
	for lineNo := 1; ; lineNo++ {
		i := indexByte(data, '\n')
		if i < 0 {
			return nil, nil, fmt.Errorf("objparser: ply: header has no end_header")
		}
		fields := strings.Fields(string(data[:i]))
		data = data[i+1:]
		bad := fmt.Errorf("objparser: ply: bad header line %d", lineNo)
		if lineNo == 1 {
			if len(fields) != 1 || fields[0] != "ply" {
				return nil, nil, fmt.Errorf("objparser: not a PLY file")
			}
			continue
		}
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "comment", "obj_info":
		case "format":
			if len(fields) < 2 {
				return nil, nil, bad
			}
			format = fields[1]
		case "element":
			if len(fields) != 3 {
				return nil, nil, bad
			}
			n, err := strconv.Atoi(fields[2])
			if err != nil || n < 0 {
				return nil, nil, bad
			}
			elements = append(elements, plyElement{name: fields[1], count: n})
		case "property":
			var p plyProperty
			switch {
			case len(fields) == 5 && fields[1] == "list" && plySizes[fields[2]] > 0:
				p = plyProperty{name: fields[4], typ: fields[3], countType: fields[2]}
			case len(fields) == 3:
				p = plyProperty{name: fields[2], typ: fields[1]}
			}
			if plySizes[p.typ] == 0 || len(elements) == 0 {
				return nil, nil, bad
			}
			e := &elements[len(elements)-1]
			e.props = append(e.props, p)
		case "end_header":
			switch format {
			case "ascii":
			case "binary_little_endian":
				r.order = binary.LittleEndian
			case "binary_big_endian":
				r.order = binary.BigEndian
			default:
				return nil, nil, fmt.Errorf("objparser: ply: unsupported format %q", format)
			}
			r.data = data
			return elements, r, nil
		default:
			return nil, nil, bad
		}
	}
}

// parsePLY reads the vertex positions, normals, texture coordinates and faces
// of an ASCII or binary PLY file. Other properties are skipped.
func parsePLY(data []byte) (*Mesh, error) {
	elements, r, err := parsePLYHeader(data)
	if err != nil {
		return nil, err
	}
	b := newBuilder()
	hasNormals, hasUVs := false, false
	for _, e := range elements {
		// Every record takes at least one byte per property, which bounds
		// the counts a corrupt header can claim.
		if len(e.props) == 0 {
			continue
		}
		if e.count > len(r.data)/len(e.props) {
			return nil, errPLYShort
		}
		column := func(names ...string) int {
			return slices.IndexFunc(e.props, func(p plyProperty) bool {
				return p.countType == "" && slices.Contains(names, p.name)
			})
		}
		var pos, nrm [3]int
		var uv [2]int
		isVertex := e.name == "vertex"
		if isVertex {
			pos = [3]int{column("x"), column("y"), column("z")}
			nrm = [3]int{column("nx"), column("ny"), column("nz")}
			uv = [2]int{column("u", "s", "texture_u"), column("v", "t", "texture_v")}
			if slices.Min(pos[:]) < 0 {
				return nil, fmt.Errorf("objparser: ply: vertices need x, y and z")
			}
			hasNormals = slices.Min(nrm[:]) >= 0
			hasUVs = slices.Min(uv[:]) >= 0
		}

		row := make([]float32, len(e.props))
		for range e.count {
			for i, p := range e.props {
				if p.countType == "" {
					v, err := r.read(p.typ)
					if err != nil {
						return nil, err
					}
					row[i] = float32(v)
					continue
				}
				n, err := r.read(p.countType)
				if err != nil {
					return nil, err
				}
				if n < 0 || n > float64(len(r.data)) {
					return nil, errPLYShort
				}
				face := e.name == "face" && (p.name == "vertex_indices" || p.name == "vertex_index")
				b.poly = b.poly[:0]
				for range int(n) {
					v, err := r.read(p.typ)
					if err != nil {
						return nil, err
					}
					if !face {
						continue
					}
					if !(v >= 0 && v < float64(len(b.positions))) {
						return nil, fmt.Errorf("objparser: ply: vertex index %v out of range", v)
					}
					vi, ti, ni := int32(v), int32(-1), int32(-1)
					if hasUVs {
						ti = vi
					}
					if hasNormals {
						ni = vi
					}
					b.poly = append(b.poly, b.vertexIndex(vi, ti, ni))
				}
				if len(b.poly) >= 3 {
					b.emitPolygon(b.poly)
				}
			}
			if isVertex {
				b.positions = append(b.positions, mathgl.Vec3{row[pos[0]], row[pos[1]], row[pos[2]]})
				if hasNormals {
					b.normals = append(b.normals, mathgl.Vec3{row[nrm[0]], row[nrm[1]], row[nrm[2]]})
				}
				if hasUVs {
					b.uvs = append(b.uvs, mathgl.Vec2{row[uv[0]], row[uv[1]]})
				}
			}
		}
	}
	return b.finish()
}
