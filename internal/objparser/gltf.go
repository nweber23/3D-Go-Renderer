package objparser

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"scop/internal/mathgl"
)

// The subset of glTF 2.0 the renderer draws: the default scene's triangle
// meshes with their node transforms, base color, base color texture, normal
// map and alpha blending. Animation, skins and extensions are not supported.

type gltfDoc struct {
	Scene  int `json:"scene"`
	Scenes []struct {
		Nodes []int `json:"nodes"`
	} `json:"scenes"`
	Nodes  []gltfNode `json:"nodes"`
	Meshes []struct {
		Primitives []gltfPrimitive `json:"primitives"`
	} `json:"meshes"`
	Accessors   []gltfAccessor `json:"accessors"`
	BufferViews []struct {
		Buffer     int `json:"buffer"`
		ByteOffset int `json:"byteOffset"`
		ByteLength int `json:"byteLength"`
		ByteStride int `json:"byteStride"`
	} `json:"bufferViews"`
	Buffers []struct {
		URI string `json:"uri"`
	} `json:"buffers"`
	Images []struct {
		URI        string `json:"uri"`
		BufferView *int   `json:"bufferView"`
	} `json:"images"`
	Textures []struct {
		Source *int `json:"source"`
	} `json:"textures"`
	Materials          []gltfMaterial `json:"materials"`
	ExtensionsRequired []string       `json:"extensionsRequired"`
}

type gltfNode struct {
	Mesh        *int      `json:"mesh"`
	Children    []int     `json:"children"`
	Matrix      []float32 `json:"matrix"`
	Translation []float32 `json:"translation"`
	Rotation    []float32 `json:"rotation"`
	Scale       []float32 `json:"scale"`
}

type gltfPrimitive struct {
	Attributes map[string]int `json:"attributes"`
	Indices    *int           `json:"indices"`
	Material   *int           `json:"material"`
	Mode       *int           `json:"mode"`
}

type gltfAccessor struct {
	BufferView    *int            `json:"bufferView"`
	ByteOffset    int             `json:"byteOffset"`
	ComponentType int             `json:"componentType"`
	Count         int             `json:"count"`
	Type          string          `json:"type"`
	Normalized    bool            `json:"normalized"`
	Sparse        json.RawMessage `json:"sparse"`
}

type gltfTexRef struct {
	Index int `json:"index"`
}

type gltfMaterial struct {
	PBR struct {
		BaseColorFactor  []float32   `json:"baseColorFactor"`
		BaseColorTexture *gltfTexRef `json:"baseColorTexture"`
	} `json:"pbrMetallicRoughness"`
	NormalTexture *gltfTexRef `json:"normalTexture"`
	AlphaMode     string      `json:"alphaMode"`
}

const (
	glbMagic     = 0x46546C67 // "glTF"
	glbJSONChunk = 0x4E4F534A
	glbBINChunk  = 0x004E4942

	// gltfMaxCorners bounds what a file that instances one mesh over and
	// over can make us allocate.
	gltfMaxCorners = 1 << 26
)

type gltfLoader struct {
	doc     gltfDoc
	path    string // of the file, for relative URIs and image names
	buffers [][]byte
	b       *builder
	visited []bool
	corners int
}

func gltfError(format string, args ...any) error {
	return fmt.Errorf("objparser: gltf: "+format, args...)
}

// parseGLTF reads a .gltf or .glb file.
func parseGLTF(data []byte, path string) (*Mesh, error) {
	l := &gltfLoader{path: path, b: newBuilder()}
	js, bin := data, []byte(nil)
	if len(data) >= 12 && binary.LittleEndian.Uint32(data) == glbMagic {
		var err error
		if js, bin, err = splitGLB(data); err != nil {
			return nil, err
		}
	}
	if err := json.Unmarshal(js, &l.doc); err != nil {
		return nil, gltfError("%w", err)
	}
	if len(l.doc.ExtensionsRequired) > 0 {
		return nil, gltfError("unsupported extensions: %s", strings.Join(l.doc.ExtensionsRequired, ", "))
	}
	for i, buf := range l.doc.Buffers {
		if buf.URI == "" && i == 0 && bin != nil {
			l.buffers = append(l.buffers, bin)
			continue
		}
		content, err := l.readURI(buf.URI)
		if err != nil {
			return nil, err
		}
		l.buffers = append(l.buffers, content)
	}
	if err := l.materials(); err != nil {
		return nil, err
	}

	if l.doc.Scene < 0 || l.doc.Scene >= len(l.doc.Scenes) {
		return nil, gltfError("no scene")
	}
	l.visited = make([]bool, len(l.doc.Nodes))
	for _, n := range l.doc.Scenes[l.doc.Scene].Nodes {
		if err := l.node(n, mathgl.Identity()); err != nil {
			return nil, err
		}
	}
	return l.b.finish()
}

// splitGLB returns the JSON and binary chunks of a binary glTF container.
func splitGLB(data []byte) (js, bin []byte, err error) {
	for rest := data[12:]; len(rest) >= 8; {
		size := uint64(binary.LittleEndian.Uint32(rest))
		kind := binary.LittleEndian.Uint32(rest[4:])
		if size > uint64(len(rest)-8) {
			return nil, nil, gltfError("truncated chunk")
		}
		chunk := rest[8 : 8+size]
		switch kind {
		case glbJSONChunk:
			js = chunk
		case glbBINChunk:
			bin = chunk
		}
		rest = rest[8+size:]
	}
	if js == nil {
		return nil, nil, gltfError("no JSON chunk")
	}
	return js, bin, nil
}

// filePath resolves a relative URI against the model's directory.
func (l *gltfLoader) filePath(uri string) (string, error) {
	name, err := url.PathUnescape(uri)
	if err != nil || name == "" || strings.Contains(name, "://") {
		return "", gltfError("unsupported URI %q", uri)
	}
	return filepath.Join(filepath.Dir(l.path), filepath.FromSlash(name)), nil
}

func (l *gltfLoader) readURI(uri string) ([]byte, error) {
	if strings.HasPrefix(uri, "data:") {
		_, encoded, ok := strings.Cut(uri, ";base64,")
		if !ok {
			return nil, gltfError("data URI is not base64")
		}
		return base64.StdEncoding.DecodeString(encoded)
	}
	path, err := l.filePath(uri)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

// view returns the bytes of a buffer view and its stride (0 if packed).
func (l *gltfLoader) view(i int) ([]byte, int, error) {
	if i < 0 || i >= len(l.doc.BufferViews) {
		return nil, 0, gltfError("bad buffer view %d", i)
	}
	v := l.doc.BufferViews[i]
	if v.Buffer < 0 || v.Buffer >= len(l.buffers) {
		return nil, 0, gltfError("bad buffer %d", v.Buffer)
	}
	buf := l.buffers[v.Buffer]
	if v.ByteOffset < 0 || v.ByteLength < 0 || v.ByteOffset > len(buf) || v.ByteLength > len(buf)-v.ByteOffset {
		return nil, 0, gltfError("buffer view %d is out of range", i)
	}
	return buf[v.ByteOffset : v.ByteOffset+v.ByteLength], v.ByteStride, nil
}

var (
	gltfComponentSizes = map[int]int{5120: 1, 5121: 1, 5122: 2, 5123: 2, 5125: 4, 5126: 4}
	gltfTypeSizes      = map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4}
)

// accessor decodes an accessor of the wanted width into a flat slice.
func (l *gltfLoader) accessor(i, width int) ([]float64, error) {
	if i < 0 || i >= len(l.doc.Accessors) {
		return nil, gltfError("bad accessor %d", i)
	}
	a := l.doc.Accessors[i]
	size := gltfComponentSizes[a.ComponentType]
	if size == 0 || gltfTypeSizes[a.Type] != width || a.BufferView == nil || a.Sparse != nil {
		return nil, gltfError("accessor %d has an unsupported layout", i)
	}
	data, stride, err := l.view(*a.BufferView)
	if err != nil {
		return nil, err
	}
	if stride == 0 {
		stride = size * width
	}
	if a.Count < 0 || a.ByteOffset < 0 || a.ByteOffset > len(data) || stride < size*width || stride > 252 ||
		a.Count > 0 && (a.Count > len(data) || (a.Count-1)*stride+size*width > len(data)-a.ByteOffset) {
		return nil, gltfError("accessor %d is out of range", i)
	}

	out := make([]float64, 0, a.Count*width)
	for n := range a.Count {
		for c := range width {
			b := data[a.ByteOffset+n*stride+c*size:]
			var v, scale float64
			switch a.ComponentType {
			case 5120:
				v, scale = float64(int8(b[0])), 127
			case 5121:
				v, scale = float64(b[0]), 255
			case 5122:
				v, scale = float64(int16(binary.LittleEndian.Uint16(b))), 32767
			case 5123:
				v, scale = float64(binary.LittleEndian.Uint16(b)), 65535
			case 5125:
				v, scale = float64(binary.LittleEndian.Uint32(b)), 1
			default:
				v, scale = float64(math.Float32frombits(binary.LittleEndian.Uint32(b))), 1
			}
			if a.Normalized {
				v = max(v/scale, -1)
			}
			out = append(out, v)
		}
	}
	return out, nil
}

// imagePath returns the name a texture is loaded by: a file path, or for an
// embedded image a key into Mesh.Images.
func (l *gltfLoader) imagePath(ref *gltfTexRef) (string, error) {
	if ref == nil {
		return "", nil
	}
	if ref.Index < 0 || ref.Index >= len(l.doc.Textures) || l.doc.Textures[ref.Index].Source == nil {
		return "", gltfError("bad texture %d", ref.Index)
	}
	src := *l.doc.Textures[ref.Index].Source
	if src < 0 || src >= len(l.doc.Images) {
		return "", gltfError("bad image %d", src)
	}
	img := l.doc.Images[src]
	if img.BufferView == nil && !strings.HasPrefix(img.URI, "data:") {
		return l.filePath(img.URI)
	}

	name := l.path + "#image" + strconv.Itoa(src)
	var content []byte
	var err error
	if img.BufferView != nil {
		content, _, err = l.view(*img.BufferView)
	} else {
		content, err = l.readURI(img.URI)
	}
	if err != nil {
		return "", err
	}
	if l.b.mesh.Images == nil {
		l.b.mesh.Images = map[string][]byte{}
	}
	l.b.mesh.Images[name] = bytes.Clone(content)
	return name, nil
}

func gltfMaterialName(i int) string { return "material " + strconv.Itoa(i) }

func (l *gltfLoader) materials() error {
	for i, src := range l.doc.Materials {
		m := DefaultMaterial()
		m.Name = gltfMaterialName(i)
		m.Kd = mathgl.Vec3{1, 1, 1}
		m.Ks = mathgl.Vec3{0.2, 0.2, 0.2}
		if f := src.PBR.BaseColorFactor; len(f) == 4 {
			// glTF factors are linear; Material colors are screen colors.
			for c := range 3 {
				m.Kd[c] = float32(math.Pow(float64(min(max(f[c], 0), 1)), 1/2.2))
			}
			if src.AlphaMode == "BLEND" {
				m.Opacity = min(max(f[3], 0), 1)
			}
		}
		var err error
		if m.MapKd, err = l.imagePath(src.PBR.BaseColorTexture); err != nil {
			return err
		}
		if m.MapBump, err = l.imagePath(src.NormalTexture); err != nil {
			return err
		}
		l.b.materials[m.Name] = m
	}
	return nil
}

// local is the node's transform relative to its parent.
func (n gltfNode) local() mathgl.Mat4 {
	if len(n.Matrix) == 16 {
		return mathgl.Mat4(n.Matrix)
	}
	m := mathgl.Identity()
	if len(n.Translation) == 3 {
		m = mathgl.Translate(mathgl.Vec3(n.Translation))
	}
	if len(n.Rotation) == 4 {
		x, y, z, w := n.Rotation[0], n.Rotation[1], n.Rotation[2], n.Rotation[3]
		m = m.Mul(mathgl.Mat4{
			1 - 2*(y*y+z*z), 2 * (x*y + z*w), 2 * (x*z - y*w), 0,
			2 * (x*y - z*w), 1 - 2*(x*x+z*z), 2 * (y*z + x*w), 0,
			2 * (x*z + y*w), 2 * (y*z - x*w), 1 - 2*(x*x+y*y), 0,
			0, 0, 0, 1,
		})
	}
	if len(n.Scale) == 3 {
		m = m.Mul(mathgl.ScaleVec(mathgl.Vec3(n.Scale)))
	}
	return m
}

func (l *gltfLoader) node(i int, parent mathgl.Mat4) error {
	if i < 0 || i >= len(l.doc.Nodes) || l.visited[i] {
		return gltfError("node %d is missing or used twice", i)
	}
	l.visited[i] = true
	n := l.doc.Nodes[i]
	world := parent.Mul(n.local())
	if n.Mesh != nil {
		if *n.Mesh < 0 || *n.Mesh >= len(l.doc.Meshes) {
			return gltfError("bad mesh %d", *n.Mesh)
		}
		for _, p := range l.doc.Meshes[*n.Mesh].Primitives {
			if err := l.primitive(p, &world); err != nil {
				return err
			}
		}
	}
	for _, child := range n.Children {
		if err := l.node(child, world); err != nil {
			return err
		}
	}
	return nil
}

// primitive appends one triangle list, strip or fan in world space.
func (l *gltfLoader) primitive(p gltfPrimitive, world *mathgl.Mat4) error {
	mode := 4
	if p.Mode != nil {
		mode = *p.Mode
	}
	if mode < 4 || mode > 6 {
		return nil // points and lines are not rendered
	}
	position, ok := p.Attributes["POSITION"]
	if !ok {
		return errors.New("objparser: gltf: primitive without positions")
	}
	pos, err := l.accessor(position, 3)
	if err != nil {
		return err
	}
	count := len(pos) / 3
	optional := func(name string, width int) ([]float64, error) {
		i, ok := p.Attributes[name]
		if !ok {
			return nil, nil
		}
		v, err := l.accessor(i, width)
		if err == nil && len(v) != count*width {
			err = gltfError("%s does not match the positions", name)
		}
		return v, err
	}
	nrm, err := optional("NORMAL", 3)
	if err != nil {
		return err
	}
	uv, err := optional("TEXCOORD_0", 2)
	if err != nil {
		return err
	}
	var indices []float64
	if p.Indices != nil {
		if indices, err = l.accessor(*p.Indices, 1); err != nil {
			return err
		}
	}
	n := count
	if indices != nil {
		n = len(indices)
	}
	if l.corners += max(n, count); l.corners > gltfMaxCorners {
		return gltfError("model is too large")
	}

	// Normals transform by the cofactors of the upper 3x3; its determinant
	// is negative for mirrored nodes, which reverses the winding.
	col := func(c int) mathgl.Vec3 { return mathgl.Vec3{world[c*4], world[c*4+1], world[c*4+2]} }
	cx, cy, cz := col(1).Cross(col(2)), col(2).Cross(col(0)), col(0).Cross(col(1))
	mirrored := col(0).Dot(cx) < 0

	b := l.b
	first := len(b.positions)
	firstN, firstT := len(b.normals), len(b.uvs)
	for v := range count {
		at := world.MulVec4(mathgl.Vec4{float32(pos[v*3]), float32(pos[v*3+1]), float32(pos[v*3+2]), 1})
		b.positions = append(b.positions, mathgl.Vec3{at[0], at[1], at[2]})
		if nrm != nil {
			d := cx.Scale(float32(nrm[v*3])).Add(cy.Scale(float32(nrm[v*3+1]))).Add(cz.Scale(float32(nrm[v*3+2])))
			if mirrored {
				d = d.Scale(-1)
			}
			b.normals = append(b.normals, d.Normalize())
		}
		if uv != nil {
			// glTF counts v from the top, the renderer from the bottom.
			b.uvs = append(b.uvs, mathgl.Vec2{float32(uv[v*2]), 1 - float32(uv[v*2+1])})
		}
	}

	b.current = ""
	if p.Material != nil {
		if *p.Material < 0 || *p.Material >= len(l.doc.Materials) {
			return gltfError("bad material %d", *p.Material)
		}
		b.current = gltfMaterialName(*p.Material)
	}

	corner := func(i int) (uint32, error) {
		v := i
		if indices != nil {
			f := indices[i]
			if !(f >= 0 && f < float64(count)) {
				return 0, gltfError("index %v is out of range", f)
			}
			v = int(f)
		}
		vi, ti, ni := int32(first+v), int32(-1), int32(-1)
		if uv != nil {
			ti = int32(firstT + v)
		}
		if nrm != nil {
			ni = int32(firstN + v)
		}
		return b.vertexIndex(vi, ti, ni), nil
	}
	for t := 0; ; t++ {
		var tri [3]int
		switch mode {
		case 4:
			tri = [3]int{t * 3, t*3 + 1, t*3 + 2}
		case 5: // strip: every other triangle is wound backwards
			tri = [3]int{t, t + 1 + t%2, t + 2 - t%2}
		case 6:
			tri = [3]int{0, t + 1, t + 2}
		}
		if max(tri[0], tri[1], tri[2]) >= n {
			return nil
		}
		if mirrored {
			tri[1], tri[2] = tri[2], tri[1]
		}
		b.poly = b.poly[:0]
		for _, i := range tri {
			idx, err := corner(i)
			if err != nil {
				return err
			}
			b.poly = append(b.poly, idx)
		}
		b.emitPolygon(b.poly)
	}
}
