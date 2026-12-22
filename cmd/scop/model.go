package main

import (
	"bytes"
	"image"
	"log"
	"math"
	"path/filepath"
	"slices"

	"github.com/go-gl/glfw/v3.3/glfw"

	"scop/internal/camera"
	"scop/internal/mathgl"
	"scop/internal/objparser"
	"scop/internal/renderer"
	"scop/models"
)

// parseModel reads a model file and prepares it for upload. It touches no
// GL state.
func parseModel(path string, opts options) (*objparser.Mesh, error) {
	m, err := parseFile(path)
	if err != nil {
		return nil, err
	}
	objparser.GenerateUVs(m, opts.uvMode)
	if opts.smooth {
		objparser.SmoothNormals(m)
	}
	log.Printf("%s: %d vertices, %d triangles, %d group(s)",
		path, len(m.Vertices), len(m.Indices)/3, len(m.Groups))
	return m, nil
}

func parseFile(path string) (*objparser.Mesh, error) {
	if path == builtinModel {
		return objparser.ParseOBJFS(models.FS, "42.obj")
	}
	return objparser.Load(path)
}

// loadResult is a model read from disk and ready for upload.
type loadResult struct {
	seq    int
	path   string
	mesh   *objparser.Mesh
	images map[texKey]*image.NRGBA // decoded material maps; nil if unusable
	err    error
}

// readModel does all the slow, GL-free work of loading a model.
func readModel(path string, opts options) loadResult {
	res := loadResult{path: path, images: map[texKey]*image.NRGBA{}}
	if res.mesh, res.err = parseModel(path, opts); res.err != nil {
		return res
	}
	for _, g := range res.mesh.Groups {
		if opts.texturePath == "" {
			res.decode(texKey{path: g.Material.MapKd}, res.mesh)
		}
		res.decode(texKey{path: g.Material.MapBump, linear: true}, res.mesh)
	}
	return res
}

func (res *loadResult) decode(key texKey, m *objparser.Mesh) {
	if _, done := res.images[key]; done || key.path == "" {
		return
	}
	var img *image.NRGBA
	var err error
	if data, ok := m.Images[key.path]; ok {
		img, err = renderer.DecodeImage(bytes.NewReader(data))
	} else {
		img, err = renderer.DecodeTexture(key.path)
	}
	switch {
	case err != nil:
		log.Print(err)
	case key.linear && renderer.IsGrayscale(img):
		log.Printf("%s: height maps are not supported, ignoring", key.path)
		img = nil
	}
	res.images[key] = img
}

// load uploads a parsed mesh and resets everything model-specific.
func (a *app) load(m *objparser.Mesh, images map[texKey]*image.NRGBA) {
	for key, img := range images {
		if _, ok := a.texCache[key]; ok {
			continue
		}
		a.texCache[key] = 0
		if img != nil {
			a.texCache[key] = renderer.UploadTexture(img, !key.linear)
		}
	}
	a.upload(m)
	center := a.glMesh.Center()
	a.maxExtent = a.glMesh.MaxExtent()
	aspect := float32(a.opts.width) / float32(max(a.opts.height, 1))
	// Measure the model as it stands, after the -up rotation.
	lo, hi := worldAABB(&a.opts.upRot, m.BBoxMin, m.BBoxMax)
	size := hi.Sub(lo)
	radius := float32(math.Hypot(float64(size[0]), float64(size[2]))) / 2
	a.cam = camera.New(center, camera.FrameDistance(radius, size[1]/2, fovY, aspect))
	a.offset, a.angle = mathgl.Vec3{}, 0
	a.smooth = m.HasNormals
	a.groupTex = make([]uint32, len(m.Groups))
	a.groupBump = make([]uint32, len(m.Groups))
	for i, g := range m.Groups {
		a.groupTex[i] = a.fallbackTex
		a.groupBump[i] = a.texCache[texKey{path: g.Material.MapBump, linear: true}]
		if a.opts.texturePath == "" && g.Material.MapKd != "" {
			if t := a.texCache[texKey{path: g.Material.MapKd}]; t != 0 {
				a.groupTex[i] = t
			}
		}
	}
	a.blended = a.blended[:0]
	for i, g := range m.Groups {
		if g.Material.Opacity < 1 {
			a.blended = append(a.blended, i)
		}
	}
	a.releaseTextures()
	a.setTitle()
}

func (a *app) setTitle() {
	title := "scop - " + filepath.Base(a.modelPath)
	if a.pending != "" {
		title += " (loading " + filepath.Base(a.pending) + "...)"
	}
	a.win.Handle().SetTitle(title)
}

// releaseTextures frees every texture the current model does not use.
func (a *app) releaseTextures() {
	for key, t := range a.texCache {
		if t != a.fallbackTex && !slices.Contains(a.groupTex, t) && !slices.Contains(a.groupBump, t) {
			if t != 0 {
				renderer.DeleteTexture(t)
			}
			delete(a.texCache, key)
		}
	}
}

// upload replaces the GPU buffers with m's.
func (a *app) upload(m *objparser.Mesh) {
	if a.glMesh != nil {
		a.glMesh.Delete()
	}
	a.mesh = m
	a.glMesh = renderer.UploadMesh(m)
}

// switchTo starts loading a model; the current one stays up meanwhile.
func (a *app) switchTo(path string) {
	a.loadSeq++
	a.pending = path
	a.setTitle()
	go func(seq int, opts options) {
		res := readModel(path, opts)
		res.seq = seq
		a.loads <- res
	}(a.loadSeq, a.opts)
}

// pollLoads takes in finished loads without blocking the frame loop. Only
// the newest request is shown; failures keep the current model.
func (a *app) pollLoads() {
	select {
	case res := <-a.loads:
		newest := res.seq == a.loadSeq
		if newest {
			a.pending = ""
		}
		switch {
		case res.err != nil:
			log.Print(res.err)
			a.models.remove(res.path)
			a.errText = loadFailure(res.path)
			a.errUntil = glfw.GetTime() + errorSeconds
		case !newest:
			a.models.add(res.path)
		default:
			a.models.show(res.path)
			a.modelPath = res.path
			a.load(res.mesh, res.images)
			a.lastTime = glfw.GetTime() // do not count the upload as a frame
		}
		a.setTitle()
	default:
	}
}

// toggleSmooth flips between flat and vertex normals. A mesh that has none
// gets them computed in the background first.
func (a *app) toggleSmooth() {
	if a.mesh.HasNormals {
		a.smooth = !a.smooth
		return
	}
	if a.smoothing == a.mesh {
		return // already under way
	}
	a.smoothing = a.mesh
	go func(of *objparser.Mesh) {
		a.smoothed <- smoothResult{of: of, mesh: smoothCopy(of)}
	}(a.mesh)
}

type smoothResult struct {
	of, mesh *objparser.Mesh
}

// smoothCopy returns m with generated normals, leaving m itself untouched.
func smoothCopy(m *objparser.Mesh) *objparser.Mesh {
	c := *m
	c.Vertices = slices.Clone(m.Vertices)
	objparser.SmoothNormals(&c)
	return &c
}

// pollSmoothing swaps in finished normals, unless the model changed since.
func (a *app) pollSmoothing() {
	select {
	case res := <-a.smoothed:
		if res.of == a.mesh {
			a.upload(res.mesh)
			a.smooth = true
		}
	default:
	}
}
