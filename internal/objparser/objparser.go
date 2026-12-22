// Package objparser loads Wavefront .obj/.mtl, glTF, STL and PLY files from scratch:
// vertices, texture coordinates, normals, polygonal faces (triangulated),
// materials, and automatic UV generation for meshes without vt data.
package objparser

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"scop/internal/mathgl"
)

// Vertex is one deduplicated vertex as uploaded to the GPU.
type Vertex struct {
	Pos    mathgl.Vec3
	Normal mathgl.Vec3
	UV     mathgl.Vec2
}

// Material holds the .mtl fields the renderer consumes.
type Material struct {
	Name       string
	Ka, Kd, Ks mathgl.Vec3
	Ns         float32
	Opacity    float32 // 1 is opaque; from d, or 1-Tr
	MapKd      string  // path resolved relative to the .mtl directory; "" if none
	MapBump    string  // tangent-space normal map, resolved like MapKd
}

// Group is a contiguous index range drawn with a single material.
type Group struct {
	Material    Material
	IndexOffset int
	IndexCount  int
}

// Mesh is the parser output: deduplicated interleaved vertices with
// triangle indices, grouped by material.
type Mesh struct {
	Vertices         []Vertex
	Indices          []uint32
	Groups           []Group
	BBoxMin, BBoxMax mathgl.Vec3
	HasNormals       bool
	HasUVs           bool
	// Images holds textures embedded in the model file, keyed by the name
	// a Material refers to them by.
	Images map[string][]byte
}

// Center returns the bounding-box center: the model's rotation pivot.
func (m *Mesh) Center() mathgl.Vec3 {
	return m.BBoxMin.Add(m.BBoxMax).Scale(0.5)
}

// ParseOBJ reads and parses the .obj file at path.
func ParseOBJ(path string) (*Mesh, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("objparser: %w", err)
	}
	return parseOBJBytes(data, filepath.Dir(path))
}

// ParseOBJFS is ParseOBJ for a file system such as an embedded one.
func ParseOBJFS(fsys fs.FS, name string) (*Mesh, error) {
	read := func(file string) ([]byte, error) { return fs.ReadFile(fsys, path.Clean(file)) }
	data, err := read(name)
	if err != nil {
		return nil, fmt.Errorf("objparser: %w", err)
	}
	b := newBuilder()
	b.readFile = read
	return b.parseBytes(data, path.Dir(name))
}

// builder accumulates parser state for one .obj file.
type builder struct {
	positions []mathgl.Vec3
	uvs       []mathgl.Vec2
	normals   []mathgl.Vec3

	mesh  Mesh
	dedup map[[3]int32]uint32

	materials map[string]Material // from mtllib files
	buckets   map[string][]uint32 // face indices per usemtl name
	current   string              // active usemtl name ("" = default)

	poly      []uint32      // corner indices of the face being assembled
	cornerBuf []mathgl.Vec3 // scratch corner positions for triangulation
	warnings  int

	readFile func(name string) ([]byte, error) // loads mtllib files
}

func warn(line int, format string, args ...any) {
	fmt.Fprintf(os.Stderr, "objparser: line %d: "+format+"\n", append([]any{line}, args...)...)
}

func newBuilder() *builder {
	return &builder{
		readFile:  os.ReadFile,
		dedup:     make(map[[3]int32]uint32),
		materials: make(map[string]Material),
		buckets:   make(map[string][]uint32),
	}
}

// finish assembles the final mesh once every line has been consumed.
func (b *builder) finish() (*Mesh, error) {
	b.finishGroups()
	if len(b.mesh.Indices) == 0 {
		return nil, fmt.Errorf("objparser: no renderable faces found")
	}
	b.computeBBox()
	// A file may give normals for only some faces; fill in the rest so
	// those do not shade with a zero vector.
	if b.mesh.HasNormals {
		fillNormals(&b.mesh)
	}
	return &b.mesh, nil
}

func indexByte(s []byte, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

func (b *builder) parseLine(line string, lineNo int, dir string) error {
	if line == "" || line[0] == '#' {
		return nil
	}
	fields := strings.Fields(line)
	switch fields[0] {
	case "v":
		if v, ok := parseVec3(fields[1:]); ok {
			b.positions = append(b.positions, v)
		} else {
			b.warnings++
			warn(lineNo, "malformed vertex %q", line)
		}
	case "vt":
		if v, ok := parseVec2(fields[1:]); ok {
			b.uvs = append(b.uvs, v)
		} else {
			b.warnings++
			warn(lineNo, "malformed texcoord %q", line)
		}
	case "vn":
		if v, ok := parseVec3(fields[1:]); ok {
			b.normals = append(b.normals, v)
		} else {
			b.warnings++
			warn(lineNo, "malformed normal %q", line)
		}
	case "f":
		return b.parseFace(fields[1:], lineNo)
	case "mtllib":
		for _, name := range b.libraryNames(line, fields, dir) {
			data, err := b.readFile(dir + "/" + name)
			if err != nil {
				b.warnings++
				warn(lineNo, "mtllib %s: %v (using default material)", name, err)
				continue
			}
			mats, err := parseMTL(data, dir)
			if err != nil {
				b.warnings++
				warn(lineNo, "mtllib %s: %v", name, err)
				continue
			}
			for k, v := range mats {
				b.materials[k] = v
			}
		}
	case "usemtl":
		if len(fields) >= 2 {
			b.current = restOfLine(line)
		}
	case "o", "g", "s", "l", "p", "vp":
		// Names, smoothing groups, lines and points are not rendered.
	default:
		b.warnings++
		warn(lineNo, "unknown directive %q", fields[0])
	}
	return nil
}

func parseFloat(fields []string) (float32, bool) {
	if len(fields) < 1 {
		return 0, false
	}
	f, err := strconv.ParseFloat(fields[0], 32)
	return float32(f), err == nil
}

func parseVec3(fields []string) (mathgl.Vec3, bool) {
	if len(fields) < 3 {
		return mathgl.Vec3{}, false
	}
	var v mathgl.Vec3
	for i := 0; i < 3; i++ {
		f, err := strconv.ParseFloat(fields[i], 32)
		if err != nil {
			return mathgl.Vec3{}, false
		}
		v[i] = float32(f)
	}
	return v, true
}

func parseVec2(fields []string) (mathgl.Vec2, bool) {
	if len(fields) < 2 {
		return mathgl.Vec2{}, false
	}
	var v mathgl.Vec2
	for i := 0; i < 2; i++ {
		f, err := strconv.ParseFloat(fields[i], 32)
		if err != nil {
			return mathgl.Vec2{}, false
		}
		v[i] = float32(f)
	}
	return v, true
}

// parseFace resolves corner references, deduplicates vertices and appends
// the triangulated polygon to the index buffer.
func (b *builder) parseFace(corners []string, lineNo int) error {
	if len(corners) < 3 {
		b.warnings++
		warn(lineNo, "face with %d corners skipped", len(corners))
		return nil
	}
	b.poly = b.poly[:0]
	for _, c := range corners {
		vi, ti, ni, err := b.resolveCorner(c, lineNo)
		if err != nil {
			return err
		}
		b.poly = append(b.poly, b.vertexIndex(vi, ti, ni))
	}
	b.emitPolygon(b.poly)
	return nil
}

// resolveCorner parses "v", "v/vt", "v//vn" or "v/vt/vn" into 0-based
// indices; -1 marks an absent component. Negative indices are relative to
// the counts parsed so far, per the .obj spec.
func (b *builder) resolveCorner(tok string, lineNo int) (vi, ti, ni int32, err error) {
	ti, ni = -1, -1
	part := tok
	rest := ""
	if i := strings.IndexByte(tok, '/'); i >= 0 {
		part, rest = tok[:i], tok[i+1:]
	}
	vi, err = resolveIndex(part, len(b.positions), lineNo, "vertex")
	if err != nil {
		return
	}
	if rest != "" {
		part = rest
		rest = ""
		if i := strings.IndexByte(part, '/'); i >= 0 {
			part, rest = part[:i], part[i+1:]
		}
		if part != "" {
			ti, err = resolveIndex(part, len(b.uvs), lineNo, "texcoord")
			if err != nil {
				return
			}
		}
		if rest != "" {
			ni, err = resolveIndex(rest, len(b.normals), lineNo, "normal")
			if err != nil {
				return
			}
		}
	}
	return
}

func resolveIndex(s string, count, lineNo int, kind string) (int32, error) {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("objparser: line %d: bad %s index %q", lineNo, kind, s)
	}
	return resolveRaw(n, count, lineNo, kind)
}

// resolveRaw turns a 1-based (possibly negative/relative) obj index into a
// 0-based slice index.
func resolveRaw(n, count, lineNo int, kind string) (int32, error) {
	switch {
	case n > 0 && n <= count:
		return int32(n - 1), nil
	case n < 0 && -n <= count:
		return int32(count + n), nil
	default:
		return 0, fmt.Errorf("objparser: line %d: %s index %d out of range (have %d)", lineNo, kind, n, count)
	}
}

// vertexIndex returns the mesh index for the (v,vt,vn) triple, adding a new
// deduplicated vertex on first sight.
func (b *builder) vertexIndex(vi, ti, ni int32) uint32 {
	key := [3]int32{vi, ti, ni}
	if idx, ok := b.dedup[key]; ok {
		return idx
	}
	v := Vertex{Pos: b.positions[vi]}
	if ti >= 0 {
		v.UV = b.uvs[ti]
		b.mesh.HasUVs = true
	}
	if ni >= 0 {
		v.Normal = b.normals[ni]
		b.mesh.HasNormals = true
	}
	idx := uint32(len(b.mesh.Vertices))
	b.mesh.Vertices = append(b.mesh.Vertices, v)
	b.dedup[key] = idx
	return idx
}

// emitPolygon triangulates the polygon (mesh-space corner indices) and
// appends the resulting triangles to the current material's bucket.
func (b *builder) emitPolygon(poly []uint32) {
	bucket := b.buckets[b.current]
	if len(poly) == 3 {
		bucket = append(bucket, poly[0], poly[1], poly[2])
	} else {
		b.cornerBuf = b.cornerBuf[:0]
		for _, idx := range poly {
			b.cornerBuf = append(b.cornerBuf, b.mesh.Vertices[idx].Pos)
		}
		bucket = triangulate(b.cornerBuf, poly, bucket)
	}
	b.buckets[b.current] = bucket
}

// finishGroups concatenates the per-material buckets into the final index
// buffer, one contiguous group per material. Groups are ordered by texture
// path then material name so consecutive draws minimize GL state changes.
func (b *builder) finishGroups() {
	names := make([]string, 0, len(b.buckets))
	for name, indices := range b.buckets {
		if len(indices) > 0 {
			names = append(names, name)
		}
	}
	sort.Slice(names, func(i, j int) bool {
		mi, mj := b.materialFor(names[i]), b.materialFor(names[j])
		if mi.MapKd != mj.MapKd {
			return mi.MapKd < mj.MapKd
		}
		return mi.Name < mj.Name
	})
	for _, name := range names {
		indices := b.buckets[name]
		b.mesh.Groups = append(b.mesh.Groups, Group{
			Material:    b.materialFor(name),
			IndexOffset: len(b.mesh.Indices),
			IndexCount:  len(indices),
		})
		b.mesh.Indices = append(b.mesh.Indices, indices...)
	}
}

// materialFor resolves a usemtl name, falling back to the default material
// (keeping the requested name) when the mtl did not define it.
func (b *builder) materialFor(name string) Material {
	if m, ok := b.materials[name]; ok {
		return m
	}
	m := DefaultMaterial()
	if name != "" {
		m.Name = name
	}
	return m
}

// DefaultMaterial is used when an .obj has no usable .mtl reference.
func DefaultMaterial() Material {
	return Material{
		Name: "default",
		Kd:   mathgl.Vec3{0.64, 0.64, 0.64},
		Ks:   mathgl.Vec3{0.5, 0.5, 0.5},
		Ns:   32,

		Opacity: 1,
	}
}

func (b *builder) computeBBox() {
	if len(b.mesh.Vertices) == 0 {
		return
	}
	min := b.mesh.Vertices[0].Pos
	max := min
	for _, v := range b.mesh.Vertices[1:] {
		for i := 0; i < 3; i++ {
			if v.Pos[i] < min[i] {
				min[i] = v.Pos[i]
			}
			if v.Pos[i] > max[i] {
				max[i] = v.Pos[i]
			}
		}
	}
	b.mesh.BBoxMin, b.mesh.BBoxMax = min, max
}

// restOfLine returns everything after the directive, keeping inner spaces.
func restOfLine(line string) string {
	_, rest := cutField(line)
	return rest
}

// cutField splits s at its first run of blanks.
func cutField(s string) (field, rest string) {
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		return s[:i], strings.TrimLeft(s[i:], " \t")
	}
	return s, ""
}

// libraryNames reads an mtllib line, which either lists several files or
// names a single one containing spaces.
func (b *builder) libraryNames(line string, fields []string, dir string) []string {
	if len(fields) > 2 {
		whole := restOfLine(line)
		if _, err := b.readFile(dir + "/" + whole); err == nil {
			return []string{whole}
		}
	}
	return fields[1:]
}
