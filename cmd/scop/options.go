package main

import (
	"flag"
	"fmt"
	"math"

	"scop/internal/mathgl"
	"scop/internal/objparser"
)

// builtinModel stands for the embedded 42 logo, shown when no model is given.
const builtinModel = "builtin:42"

// options is the validated command line.
type options struct {
	speed        float64
	texturePath  string
	width        int
	height       int
	uvMode       objparser.UVMode
	wireframe    bool
	vsync        bool
	recordDir    string
	recordFrames int
	upRot        mathgl.Mat4
	smooth       bool
	shadeMode    int32
	debug        bool
	models       []string // Tab cycles through these
}

func parseOptions() (options, error) {
	var o options
	flag.Float64Var(&o.speed, "speed", 0.8, "rotation speed in radians per second")
	flag.StringVar(&o.texturePath, "texture", "", "texture image (png/jpeg); overrides mtl map_Kd")
	flag.IntVar(&o.width, "width", 1280, "window width")
	flag.IntVar(&o.height, "height", 720, "window height")
	uv := flag.String("uv", "auto", "uv generation: auto|planar|cylindrical|spherical")
	flag.BoolVar(&o.wireframe, "wireframe-start", false, "start with the wireframe overlay enabled")
	flag.BoolVar(&o.vsync, "vsync", true, "synchronize buffer swaps with the display")
	flag.StringVar(&o.recordDir, "record", "", "dump a scripted demo as PNG frames into this dir, then exit")
	flag.IntVar(&o.recordFrames, "frames", 120, "frame count for -record (fixed 30 fps timestep)")
	up := flag.String("up", "y", "model's up axis: x|y|z (rotates Z-up scans upright)")
	flag.BoolVar(&o.smooth, "smooth", false, "start with smooth (vertex) normals, generating them if the model has none")
	shade := flag.Int("shade", 0, "start shading mode: 0 faces, 1 normals, 2 uv checker")
	flag.BoolVar(&o.debug, "debug", false, "log frame timings to stdout")
	flag.Usage = usage
	flag.Parse()

	var err error
	if o.uvMode, err = objparser.ParseUVMode(*uv); err != nil {
		return o, err
	}
	if o.upRot, err = upRotation(*up); err != nil {
		return o, err
	}
	if *shade < 0 || *shade >= shadeModes {
		return o, fmt.Errorf("-shade must be 0 to %d, got %d", shadeModes-1, *shade)
	}
	o.shadeMode = int32(*shade)
	o.models = flag.Args()
	if len(o.models) == 0 {
		o.models = []string{builtinModel}
	}
	return o, nil
}

// upRotation rotates a model whose up axis is x, y or z so it stands on y.
func upRotation(axis string) (mathgl.Mat4, error) {
	switch axis {
	case "y":
		return mathgl.Identity(), nil
	case "z":
		return mathgl.RotateX(-math.Pi / 2), nil
	case "x":
		return mathgl.RotateZ(math.Pi / 2), nil
	}
	return mathgl.Mat4{}, fmt.Errorf("-up must be x, y or z, got %q", axis)
}

func usage() {
	fmt.Fprintf(flag.CommandLine.Output(),
		`usage: scop [flags] [model ...]

Renders a .obj, .gltf, .glb, .stl or .ply model (default: the built-in 42 logo).

Flags:
`)
	flag.PrintDefaults()
	fmt.Fprint(flag.CommandLine.Output(), `
Controls:
  drag / scroll        orbit camera / zoom (orbit mode)
  shift-drag / middle  pan (orbit mode)
  WASD + mouse         move / look (fly mode)  [Space/Ctrl: up/down]
  C                    toggle camera mode (orbit <-> fly)
  arrows, IJKL, U/O    translate object on X/Y/Z
  T                    toggle color <-> texture (crossfade)
  F                    toggle wireframe overlay
  N                    cycle shading: faces / normals / uv checker
  M                    toggle smooth / flat normals
  , .  and  [ ]        move the light around / up and down
  V                    toggle normal maps
  Tab                  next model (several can be given; drop files onto the window)
  P                    pause / resume rotation
  B                    cycle background color
  R                    reset view and object transforms
  F1                   toggle FPS overlay
  F2                   toggle vsync
  F11                  toggle fullscreen
  F12                  screenshot (PNG)
  Esc                  quit
`)
}
