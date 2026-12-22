package objparser

import (
	"testing"

	"scop/internal/mathgl"
)

// Two coplanar triangles sharing an edge, but with split (seam) vertices:
// welding by position must still give every vertex the same +Z normal.
func TestSmoothNormalsWeldsSeams(t *testing.T) {
	p := []mathgl.Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {1, 0, 0}, {1, 1, 0}, {0, 1, 0}}
	m := &Mesh{Indices: []uint32{0, 1, 2, 3, 4, 5}}
	for _, v := range p {
		m.Vertices = append(m.Vertices, Vertex{Pos: v})
	}
	SmoothNormals(m)
	if !m.HasNormals {
		t.Fatal("HasNormals not set")
	}
	for i, v := range m.Vertices {
		if v.Normal != (mathgl.Vec3{0, 0, 1}) {
			t.Errorf("vertex %d normal = %v, want +Z", i, v.Normal)
		}
	}
}

func TestPartialNormalsAreFilled(t *testing.T) {
	m, err := parseOBJBytes([]byte("v 0 0 0\nv 1 0 0\nv 0 1 0\nv 0 0 1\n"+
		"vn 0 0 -1\nf 1//1 2//1 3//1\nf 1 2 4\n"), ".")
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range m.Vertices {
		if v.Normal.Len() == 0 {
			t.Errorf("vertex %d has a zero normal", i)
		}
	}
	if got := m.Vertices[0].Normal; got != (mathgl.Vec3{0, 0, -1}) {
		t.Errorf("file normal overwritten: %v", got)
	}
}
