package main

import (
	"image"
	"log"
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
	return objparser.ParseOBJ(path)
}

// loadResult is a model read from disk and ready for upload.
type loadResult struct {
	seq    int
	path   string
	mesh   *objparser.Mesh
	images map[string]*image.RGBA // decoded map_Kd textures by path
	err    error
}

// readModel does all the slow, GL-free work of loading a model.
func readModel(path string, opts options) loadResult {
	res := loadResult{path: path, images: map[string]*image.RGBA{}}
	if res.mesh, res.err = parseModel(path, opts); res.err != nil || opts.texturePath != "" {
		return res
	}
	for _, g := range res.mesh.Groups {
		file := g.Material.MapKd
		if _, done := res.images[file]; done || file == "" {
			continue
		}
		img, err := renderer.DecodeTexture(file)
		if err != nil {
			log.Print(err)
		}
		res.images[file] = img // nil marks a texture that failed
	}
	return res
}

// load uploads a parsed mesh and resets everything model-specific.
func (a *app) load(m *objparser.Mesh, images map[string]*image.RGBA) {
	for path, img := range images {
		if _, ok := a.texCache[path]; ok {
			continue
		}
		a.texCache[path] = 0
		if img != nil {
			a.texCache[path] = renderer.UploadTexture(img)
		}
	}
	a.upload(m)
	center := a.glMesh.Center()
	a.maxExtent = a.glMesh.MaxExtent()
	a.cam = camera.New(center, 1.4*a.maxExtent)
	a.offset, a.angle = mathgl.Vec3{}, 0
	a.smooth = m.HasNormals
	a.groupTex = make([]uint32, len(m.Groups))
	for i, g := range m.Groups {
		a.groupTex[i] = a.fallbackTex
		if a.opts.texturePath == "" && g.Material.MapKd != "" {
			if t := a.texCache[g.Material.MapKd]; t != 0 {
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
	for path, t := range a.texCache {
		if t != a.fallbackTex && !slices.Contains(a.groupTex, t) {
			if t != 0 {
				renderer.DeleteTexture(t)
			}
			delete(a.texCache, path)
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

// toggleSmooth flips between flat and vertex normals, building the latter
// for a mesh that has none.
func (a *app) toggleSmooth() {
	if a.mesh.HasNormals {
		a.smooth = !a.smooth
		return
	}
	objparser.SmoothNormals(a.mesh)
	a.upload(a.mesh)
	a.smooth = true
}
