package main

import (
	"fmt"
	"image"
	"log"
	"os"
	"path/filepath"

	"github.com/go-gl/gl/v4.1-core/gl"
	"github.com/go-gl/glfw/v3.3/glfw"

	"scop/internal/camera"
	"scop/internal/mathgl"
	"scop/internal/objparser"
	"scop/internal/renderer"
	"scop/internal/window"
	"scop/models"
	"scop/shaders"
)

const shadeModes = 3

var backgrounds = [...][3]float32{{0.12, 0.12, 0.14}, {0.02, 0.02, 0.03}, {0.9, 0.9, 0.92}, {0.1, 0.2, 0.35}}

// app is everything the frame loop reads and writes.
type app struct {
	opts    options
	win     *window.Window
	input   *window.Input
	shader  *renderer.Shader
	overlay *renderer.Overlay

	texCache    map[texKey]uint32
	fallbackTex uint32

	// Current model.
	mesh      *objparser.Mesh
	glMesh    *renderer.GLMesh
	groupTex  []uint32
	groupBump []uint32 // normal map per group, 0 if none
	blended   []int    // indices of the transparent groups
	modelPath string
	models    playlist
	dropped   []string

	errText  []byte // last load failure, shown until errUntil
	errUntil float64

	smoothed  chan smoothResult
	smoothing *objparser.Mesh // mesh whose normals are being computed

	loads   chan loadResult // models parsed in the background
	loadSeq int             // newest request; older results are not shown
	pending string          // path being loaded, "" when idle

	// Matrices live here because passing a local to GL would move it to the
	// heap on every frame.
	model, view, proj mathgl.Mat4

	cam       *camera.Camera
	offset    mathgl.Vec3 // object translation from IJKL/arrows/UO
	angle     float32
	maxExtent float32

	smooth    bool // use vertex normals (true) or derivative flat normals
	wireframe bool
	bumps     bool // apply normal maps
	paused    bool
	showFPS   bool
	shadeMode int32
	bgIdx     int
	fade      fader
	light     light
	stats     frameStats
	lastTime  float64
	frameNo   int
}

// run opens the window and drives the frame loop until it is closed.
func run(opts options) error {
	first := readModel(opts.models[0], opts)
	if first.err != nil {
		return first.err
	}

	win, err := window.New(opts.width, opts.height, "scop")
	if err != nil {
		return err
	}
	defer win.Terminate()
	log.Printf("OpenGL %s", win.GLVersion())

	a := &app{
		opts:      opts,
		win:       win,
		input:     window.Attach(win.Handle()),
		loads:     make(chan loadResult),
		smoothed:  make(chan smoothResult),
		texCache:  make(map[texKey]uint32),
		models:    playlist{paths: opts.models},
		modelPath: opts.models[0],
		wireframe: opts.wireframe,
		shadeMode: opts.shadeMode,
		showFPS:   true,
		light:     defaultLight(),
		bumps:     true,
		stats:     frameStats{text: make([]byte, 0, 32)},
	}
	if err := a.initGL(); err != nil {
		return err
	}
	a.load(first.mesh, first.images)
	win.Handle().SetDropCallback(func(_ *glfw.Window, names []string) {
		a.dropped = append(a.dropped, names...)
	})
	if opts.recordDir != "" {
		if err := os.MkdirAll(opts.recordDir, 0o755); err != nil {
			return err
		}
	}

	a.lastTime = glfw.GetTime()
	for !win.ShouldClose() {
		dt := a.tick()
		a.handleInput(dt)
		a.pollLoads()
		a.pollSmoothing()
		a.fade.step(dt)
		a.stats.add(dt, opts.debug)
		a.draw()
		if opts.recordDir != "" {
			done, err := a.record()
			if done || err != nil {
				return err
			}
		}
		win.SwapAndPoll()
	}
	return nil
}

func (a *app) initGL() error {
	a.win.SetVSync(a.opts.vsync)
	var err error
	if a.shader, err = renderer.NewShader(shaders.ScopVert, shaders.ScopFrag); err != nil {
		return err
	}
	if a.overlay, err = renderer.NewOverlay(); err != nil {
		return err
	}
	// Texture priority per group: -texture flag > mtl map_Kd > generated
	// default.
	img, err := defaultTexture()
	if err != nil {
		return err
	}
	a.fallbackTex = renderer.UploadTexture(img, true)
	if a.opts.texturePath != "" {
		if t := a.texture(a.opts.texturePath); t != 0 {
			a.fallbackTex = t
		}
	}
	gl.Enable(gl.DEPTH_TEST)
	a.setBackground(0)
	return nil
}

func defaultTexture() (*image.NRGBA, error) {
	f, err := models.FS.Open("default_texture.png")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return renderer.DecodeImage(f)
}

// tick returns the time since the previous frame and advances the rotation.
func (a *app) tick() float32 {
	now := glfw.GetTime()
	dt := float32(now - a.lastTime)
	a.lastTime = now
	if a.opts.recordDir != "" {
		dt = 1.0 / 30 // deterministic timestep
		// Scripted demo: fade to texture at 1/3, back to color at 2/3.
		switch a.frameNo {
		case a.opts.recordFrames / 3, 2 * a.opts.recordFrames / 3:
			a.fade.toggle()
		}
	}
	if !a.paused {
		a.angle += float32(a.opts.speed) * dt
	}
	return dt
}

// record saves the frame just drawn and reports whether the demo is over.
func (a *app) record() (bool, error) {
	fbW, fbH := a.win.FramebufferSize()
	name := filepath.Join(a.opts.recordDir, fmt.Sprintf("f%04d.png", a.frameNo))
	if _, err := renderer.ScreenshotTo(fbW, fbH, name); err != nil {
		return true, err
	}
	a.frameNo++
	return a.frameNo >= a.opts.recordFrames, nil
}

func (a *app) setBackground(i int) {
	a.bgIdx = i
	bg := backgrounds[i]
	gl.ClearColor(bg[0], bg[1], bg[2], 1)
}

// texKey identifies a cached texture. The same file is uploaded differently
// as a color map and as a normal map.
type texKey struct {
	path   string
	linear bool
}

// texture returns the GL texture for a color image, loading it once. 0 means
// the file could not be loaded.
func (a *app) texture(path string) uint32 {
	key := texKey{path: path}
	if t, ok := a.texCache[key]; ok {
		return t
	}
	img, err := renderer.DecodeTexture(path)
	var t uint32
	if err != nil {
		log.Print(err)
	} else {
		t = renderer.UploadTexture(img, true)
	}
	a.texCache[key] = t
	return t
}
