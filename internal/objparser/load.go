package objparser

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Load reads a model, picking the format from the file extension: .stl, .ply,
// and Wavefront .obj for everything else.
func Load(path string) (*Mesh, error) {
	var parse func([]byte) (*Mesh, error)
	switch strings.ToLower(filepath.Ext(path)) {
	case ".stl":
		parse = parseSTL
	case ".ply":
		parse = parsePLY
	default:
		return ParseOBJ(path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("objparser: %w", err)
	}
	return parse(data)
}
