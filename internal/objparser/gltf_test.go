package objparser

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"scop/internal/mathgl"
)

// triangleBuffer holds three positions, three UVs and three indices.
func triangleBuffer() []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, []float32{0, 0, 0, 1, 0, 0, 0, 1, 0})
	binary.Write(&b, binary.LittleEndian, []float32{0, 0, 1, 0, 0, 1})
	binary.Write(&b, binary.LittleEndian, []uint16{0, 1, 2, 0})
	return b.Bytes()
}

// triangleJSON describes it: a moved parent and a mirrored child.
const triangleJSON = `{
"scenes":[{"nodes":[0]}],
"nodes":[{"translation":[10,0,0],"children":[1]},{"mesh":0,"scale":[-2,2,2]}],
"meshes":[{"primitives":[{"attributes":{"POSITION":0,"TEXCOORD_0":1},"indices":2,"material":0}]}],
"materials":[{"alphaMode":"BLEND","pbrMetallicRoughness":{"baseColorFactor":[1,0,0,0.5],"baseColorTexture":{"index":0}}}],
"textures":[{"source":0}],
"images":[{"uri":"data:image/png;base64,aGVsbG8="}],
"accessors":[
 {"bufferView":0,"componentType":5126,"count":3,"type":"VEC3"},
 {"bufferView":1,"componentType":5126,"count":3,"type":"VEC2"},
 {"bufferView":2,"componentType":5123,"count":3,"type":"SCALAR"}],
"bufferViews":[{"buffer":0,"byteLength":36},{"buffer":0,"byteOffset":36,"byteLength":24},{"buffer":0,"byteOffset":60,"byteLength":6}],
"buffers":[{BUFFER"byteLength":68}]}`

func triangleGLB() []byte {
	js := []byte(strings.Replace(triangleJSON, "BUFFER", "", 1))
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	bin := triangleBuffer()
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, []uint32{glbMagic, 2, uint32(28 + len(js) + len(bin))})
	binary.Write(&b, binary.LittleEndian, []uint32{uint32(len(js)), glbJSONChunk})
	b.Write(js)
	binary.Write(&b, binary.LittleEndian, []uint32{uint32(len(bin)), glbBINChunk})
	b.Write(bin)
	return b.Bytes()
}

func TestLoadGLTF(t *testing.T) {
	uri := `"uri":"data:application/octet-stream;base64,` + base64.StdEncoding.EncodeToString(triangleBuffer()) + `",`
	for name, data := range map[string][]byte{
		"t.glb":  triangleGLB(),
		"t.gltf": []byte(strings.Replace(triangleJSON, "BUFFER", uri, 1)),
	} {
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		m, err := Load(path)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if m.BBoxMin != (mathgl.Vec3{8, 0, 0}) || m.BBoxMax != (mathgl.Vec3{10, 2, 0}) {
			t.Errorf("%s: bbox = %v %v", name, m.BBoxMin, m.BBoxMax)
		}
		mat := m.Groups[0].Material
		if mat.Opacity != 0.5 || mat.Kd != (mathgl.Vec3{1, 0, 0}) {
			t.Errorf("%s: material = %+v", name, mat)
		}
		if string(m.Images[mat.MapKd]) != "hello" {
			t.Errorf("%s: embedded image %q not kept", name, mat.MapKd)
		}
		// Mirroring reverses the corners so the face still points to +z.
		a, b, c := m.Vertices[m.Indices[0]], m.Vertices[m.Indices[1]], m.Vertices[m.Indices[2]]
		if n := b.Pos.Sub(a.Pos).Cross(c.Pos.Sub(a.Pos)); n[2] <= 0 {
			t.Errorf("%s: face normal = %v", name, n)
		}
		if a.UV != (mathgl.Vec2{0, 1}) {
			t.Errorf("%s: first uv = %v, want v flipped", name, a.UV)
		}
	}
}

func TestBrokenGLTF(t *testing.T) {
	good := string(triangleGLB())
	for name, data := range map[string]string{
		"truncated": good[:len(good)-20],
		"cycle":     strings.Replace(good, `"mesh":0,`, `"children":[0],`, 1),
		"overrun":   strings.Replace(good, `"count":3,"type":"VEC3"`, `"count":9,"type":"VEC3"`, 1),
		"extension": `{"extensionsRequired":["KHR_draco_mesh_compression"]}`,
	} {
		if _, err := parseGLTF([]byte(data), "t.glb"); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func FuzzGLTF(f *testing.F) {
	f.Add(triangleGLB())
	f.Fuzz(func(t *testing.T, data []byte) {
		// A path below a missing directory keeps file URIs from reading.
		parseGLTF(data, filepath.Join("no-such-dir", "m.glb"))
	})
}
