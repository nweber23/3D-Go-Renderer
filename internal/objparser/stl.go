package objparser

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"strings"

	"scop/internal/mathgl"
)

const (
	stlHeader   = 84 // 80 bytes of comment and a uint32 triangle count
	stlTriangle = 50 // normal, three corners, attribute count
)

// parseSTL reads binary or ASCII STL. Corners at the same position are
// welded; the per-facet normals are ignored since the renderer derives them.
func parseSTL(data []byte) (*Mesh, error) {
	b := newBuilder()
	seen := make(map[mathgl.Vec3]uint32)
	corner := func(p mathgl.Vec3) {
		idx, ok := seen[p]
		if !ok {
			b.positions = append(b.positions, p)
			idx = b.vertexIndex(int32(len(b.positions)-1), -1, -1)
			seen[p] = idx
		}
		b.poly = append(b.poly, idx)
	}

	// Binary files may also start with "solid", so the size decides first.
	var count uint64
	if len(data) >= stlHeader {
		count = uint64(binary.LittleEndian.Uint32(data[80:]))
	}
	ascii := bytes.HasPrefix(bytes.TrimSpace(data), []byte("solid"))
	switch size := stlHeader + count*stlTriangle; {
	case len(data) >= stlHeader && (uint64(len(data)) == size || !ascii && uint64(len(data)) > size):
		for t := range int(count) {
			rec := data[stlHeader+t*stlTriangle+12:] // skip the normal
			b.poly = b.poly[:0]
			for c := range 3 {
				var p mathgl.Vec3
				for a := range p {
					p[a] = math.Float32frombits(binary.LittleEndian.Uint32(rec[c*12+a*4:]))
				}
				corner(p)
			}
			b.emitPolygon(b.poly)
		}
	case ascii:
		lineNo := 0
		for line := range strings.Lines(string(data)) {
			lineNo++
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			switch fields[0] {
			case "outer":
				b.poly = b.poly[:0]
			case "vertex":
				p, ok := parseVec3(fields[1:])
				if !ok {
					return nil, fmt.Errorf("objparser: line %d: malformed vertex", lineNo)
				}
				corner(p)
			case "endloop":
				if len(b.poly) >= 3 {
					b.emitPolygon(b.poly)
				}
				b.poly = b.poly[:0]
			}
		}
	default:
		return nil, fmt.Errorf("objparser: not an STL file, or truncated")
	}
	return b.finish()
}
