package objparser

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Load reads a model, picking the format from the file extension: .gltf,
// .glb, .stl, .ply, and Wavefront .obj for everything else.
func Load(path string) (*Mesh, error) {
	var parse func([]byte) (*Mesh, error)
	switch strings.ToLower(filepath.Ext(path)) {
	case ".stl":
		parse = parseSTL
	case ".ply":
		parse = parsePLY
	case ".gltf", ".glb":
		parse = func(data []byte) (*Mesh, error) { return parseGLTF(data, path) }
	default:
		return ParseOBJ(path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("objparser: %w", err)
	}
	return parse(data)
}
