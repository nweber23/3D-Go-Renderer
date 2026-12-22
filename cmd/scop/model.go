package main

import (
	"log"
	"path/filepath"
	"slices"

	"github.com/go-gl/glfw/v3.3/glfw"

	"scop/internal/camera"
	"scop/internal/mathgl"
	"scop/internal/objparser"
	"scop/internal/renderer"
)

// parseModel reads a model file and prepares it for upload. It touches no
// GL state.
func parseModel(path string, opts options) (*objparser.Mesh, error) {
	m, err := objparser.ParseOBJ(path)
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

// load uploads a parsed mesh and resets everything model-specific.
func (a *app) load(m *objparser.Mesh) {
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
			if t := a.texture(g.Material.MapKd); t != 0 {
				a.groupTex[i] = t
			}
		}
	}
	a.releaseTextures()
	a.win.Handle().SetTitle("scop - " + filepath.Base(a.modelPath))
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

// switchTo parses a model file and swaps it in; failures keep the old one.
func (a *app) switchTo(path string) {
	m, err := parseModel(path, a.opts)
	if err != nil {
		log.Print(err)
		a.models.remove(path)
		return
	}
	a.models.show(path)
	a.modelPath = path
	a.load(m)
	a.lastTime = glfw.GetTime() // do not count the load as a frame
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
