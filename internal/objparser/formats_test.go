package objparser

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"scop/internal/mathgl"
)

// Two triangles sharing an edge, in every supported encoding.
var quadCorners = []mathgl.Vec3{{0, 0, 0}, {1, 0, 0}, {1, 1, 0}, {0, 0, 0}, {1, 1, 0}, {0, 1, 0}}

func binarySTL(header string) []byte {
	var b bytes.Buffer
	b.Write(append([]byte(header), make([]byte, 80-len(header))...))
	binary.Write(&b, binary.LittleEndian, uint32(2))
	for t := range 2 {
		binary.Write(&b, binary.LittleEndian, mathgl.Vec3{})
		binary.Write(&b, binary.LittleEndian, quadCorners[t*3:t*3+3])
		binary.Write(&b, binary.LittleEndian, uint16(0))
	}
	return b.Bytes()
}

func asciiSTL() []byte {
	var b bytes.Buffer
	b.WriteString("solid q\n")
	for t := range 2 {
		b.WriteString("facet normal 0 0 1\nouter loop\n")
		for _, p := range quadCorners[t*3 : t*3+3] {
			fmt.Fprintf(&b, "vertex %g %g %g\n", p[0], p[1], p[2])
		}
		b.WriteString("endloop\nendfacet\n")
	}
	b.WriteString("endsolid q\n")
	return b.Bytes()
}

const plyHead = `ply
format %s 1.0
comment test quad
element vertex 4
property float x
property float y
property float z
property uchar red
property float s
property float t
element face 1
property list uchar int vertex_indices
end_header
`

func asciiPLY() []byte {
	return fmt.Appendf(nil, plyHead+"0 0 0 9 0 0\n1 0 0 9 1 0\n1 1 0 9 1 1\n0 1 0 9 0 1\n4 0 1 2 3\n", "ascii")
}

func binaryPLY(format string, order binary.ByteOrder) []byte {
	b := bytes.NewBuffer(fmt.Appendf(nil, plyHead, format))
	for _, p := range [][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
		binary.Write(b, order, [3]float32{p[0], p[1], 0})
		b.WriteByte(9)
		binary.Write(b, order, p)
	}
	b.WriteByte(4)
	binary.Write(b, order, [4]int32{0, 1, 2, 3})
	return b.Bytes()
}

func TestLoadFormats(t *testing.T) {
	files := map[string][]byte{
		"binary.stl": binarySTL("binary"),
		"solid.STL":  binarySTL("solid but binary"),
		"ascii.stl":  asciiSTL(),
		"ascii.ply":  asciiPLY(),
		"le.ply":     binaryPLY("binary_little_endian", binary.LittleEndian),
		"be.ply":     binaryPLY("binary_big_endian", binary.BigEndian),
	}
	for name, data := range files {
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		m, err := Load(path)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(m.Vertices) != 4 || len(m.Indices) != 6 {
			t.Errorf("%s: %d vertices, %d indices, want 4 and 6", name, len(m.Vertices), len(m.Indices))
		}
		if m.BBoxMax != (mathgl.Vec3{1, 1, 0}) {
			t.Errorf("%s: bbox max = %v", name, m.BBoxMax)
		}
		if isPLY := filepath.Ext(name) == ".ply"; m.HasUVs != isPLY {
			t.Errorf("%s: HasUVs = %v", name, m.HasUVs)
		}
	}
}

func TestBrokenFormats(t *testing.T) {
	bad := map[string]func() (*Mesh, error){
		"short stl": func() (*Mesh, error) { return parseSTL(binarySTL("x")[:100]) },
		"short ply": func() (*Mesh, error) { return parsePLY(asciiPLY()[:len(asciiPLY())-6]) },
		"not ply":   func() (*Mesh, error) { return parsePLY([]byte("solid\n")) },
		"huge count": func() (*Mesh, error) {
			return parsePLY([]byte("ply\nformat ascii 1.0\nelement vertex 999999999\nproperty float x\nend_header\n"))
		},
		"bad index": func() (*Mesh, error) {
			return parsePLY(bytes.Replace(asciiPLY(), []byte("4 0 1 2 3"), []byte("4 0 1 2 9"), 1))
		},
		"no position": func() (*Mesh, error) {
			return parsePLY([]byte("ply\nformat ascii 1.0\nelement vertex 1\nproperty float q\nend_header\n1\n"))
		},
	}
	for name, parse := range bad {
		if _, err := parse(); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

// The parsers take untrusted files: they may fail, but must not panic.
func FuzzSTL(f *testing.F) {
	f.Add(binarySTL("x"))
	f.Add(asciiSTL())
	f.Fuzz(func(t *testing.T, data []byte) { parseSTL(data) })
}

func FuzzPLY(f *testing.F) {
	f.Add(asciiPLY())
	f.Add(binaryPLY("binary_little_endian", binary.LittleEndian))
	f.Fuzz(func(t *testing.T, data []byte) { parsePLY(data) })
}

func FuzzOBJ(f *testing.F) {
	f.Add([]byte("v 0 0 0\nv 1 0 0\nv 0 1 0\nvt 0 0\nvn 0 0 1\nf 1/1/1 2//1 -1\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		b := newBuilder()
		b.readFile = func(string) ([]byte, error) { return data, nil }
		b.parseBytes(data, ".")
	})
}

func FuzzMTL(f *testing.F) {
	f.Add([]byte("newmtl a\nNs 1\nKd 1 1 1\nd 1\nmap_Kd a.png\nbump b.png\n"))
	f.Fuzz(func(t *testing.T, data []byte) { parseMTL(data, ".") })
}
