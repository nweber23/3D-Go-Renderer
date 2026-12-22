package main

import (
	"testing"

	"scop/internal/mathgl"
	"scop/internal/objparser"
)

func TestSmoothCopyLeavesOriginal(t *testing.T) {
	m := &objparser.Mesh{
		Vertices: []objparser.Vertex{{Pos: mathgl.Vec3{0, 0, 0}}, {Pos: mathgl.Vec3{1, 0, 0}}, {Pos: mathgl.Vec3{0, 1, 0}}},
		Indices:  []uint32{0, 1, 2},
	}
	got := smoothCopy(m)
	if got.Vertices[0].Normal != (mathgl.Vec3{0, 0, 1}) || !got.HasNormals {
		t.Errorf("copy = %+v", got.Vertices[0])
	}
	if m.HasNormals || m.Vertices[0].Normal != (mathgl.Vec3{}) {
		t.Error("the original mesh changed")
	}
}
