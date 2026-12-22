package main

import (
	"cmp"
	"log"
	"math"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"scop/internal/mathgl"
)

// Frame state that needs no GL, so it can be unit tested.

const fadeDuration = 0.4 // seconds for the color <-> texture crossfade

// fader eases the color/texture blend toward its target.
type fader struct {
	mix, target float32 // 0 = flat color, 1 = textured
}

func (f *fader) toggle() { f.target = 1 - f.target }

func (f *fader) step(dt float32) {
	d := dt / fadeDuration
	if f.mix < f.target {
		f.mix = min(f.mix+d, f.target)
	} else {
		f.mix = max(f.mix-d, f.target)
	}
}

// value is the smoothstepped blend handed to the shader.
func (f *fader) value() float32 { return f.mix * f.mix * (3 - 2*f.mix) }

// frameStats aggregates frame timings into the overlay text.
type frameStats struct {
	frames     int
	accum      float64
	culled     int
	text       []byte // reused: no per-frame allocations
	memStats   runtime.MemStats
	lastAllocs uint64
}

// add counts one frame and refreshes the readout twice a second.
func (s *frameStats) add(dt float32, debug bool) {
	s.frames++
	s.accum += float64(dt)
	if s.accum < 0.5 {
		return
	}
	avgMs := s.accum / float64(s.frames) * 1000
	fps := int64(float64(s.frames)/s.accum + 0.5)
	s.text = append(s.text[:0], "FPS "...)
	s.text = strconv.AppendInt(s.text, fps, 10)
	s.text = append(s.text, " / "...)
	s.text = strconv.AppendFloat(s.text, avgMs, 'f', 2, 64)
	s.text = append(s.text, "ms"...)
	if debug {
		runtime.ReadMemStats(&s.memStats)
		allocs := float64(s.memStats.Mallocs-s.lastAllocs) / float64(s.frames)
		s.lastAllocs = s.memStats.Mallocs
		log.Printf("frames=%d avg=%.3fms fps=%d culled=%d allocs/frame=%.2f",
			s.frames, avgMs, fps, s.culled, allocs)
	}
	s.frames, s.accum, s.culled = 0, 0, 0
}

// sortBackToFront orders transparent group indices farthest first, so that
// blending composes correctly. It does not allocate.
func sortBackToFront(order []int, centers []mathgl.Vec3, model *mathgl.Mat4, eye mathgl.Vec3) {
	dist := func(i int) float32 {
		c := centers[i]
		w := model.MulVec4(mathgl.Vec4{c[0], c[1], c[2], 1})
		d := mathgl.Vec3{w[0], w[1], w[2]}.Sub(eye)
		return d.Dot(d)
	}
	slices.SortFunc(order, func(a, b int) int { return cmp.Compare(dist(b), dist(a)) })
}

// worldAABB transforms a local-space bounding box through the model matrix
// and returns the world-space box enclosing all eight corners.
func worldAABB(model *mathgl.Mat4, bmin, bmax mathgl.Vec3) (mathgl.Vec3, mathgl.Vec3) {
	var wmin, wmax mathgl.Vec3
	for c := 0; c < 8; c++ {
		corner := mathgl.Vec4{bmin[0], bmin[1], bmin[2], 1}
		for a := 0; a < 3; a++ {
			if c&(1<<a) != 0 {
				corner[a] = bmax[a]
			}
		}
		w := model.MulVec4(corner)
		if c == 0 {
			wmin = mathgl.Vec3{w[0], w[1], w[2]}
			wmax = wmin
			continue
		}
		for a := 0; a < 3; a++ {
			wmin[a] = min(wmin[a], w[a])
			wmax[a] = max(wmax[a], w[a])
		}
	}
	return wmin, wmax
}

const errorSeconds = 4 // how long a load failure stays on screen

// loadFailure is the on-screen message for a model that did not load. The
// overlay font has capitals only; the terminal has the full error.
func loadFailure(path string) []byte {
	return []byte("FAILED TO LOAD " + strings.ToUpper(filepath.Base(path)))
}

const (
	lightSpeed    = 1.5 // radians per second while a light key is held
	maxLightPitch = math.Pi / 2
)

// light is the direction of the single distant light, as angles so the keys
// can move it around the model.
type light struct{ yaw, pitch float32 }

// defaultLight shines from the upper front right.
func defaultLight() light { return light{yaw: 0.588, pitch: 0.772} }

func (l *light) turn(yaw, pitch float32) {
	l.yaw += yaw
	l.pitch = min(max(l.pitch+pitch, -maxLightPitch), maxLightPitch)
}

// direction is the unit vector from the model toward the light.
func (l light) direction() mathgl.Vec3 {
	sy, cy := math.Sincos(float64(l.yaw))
	sp, cp := math.Sincos(float64(l.pitch))
	return mathgl.Vec3{float32(cp * sy), float32(sp), float32(cp * cy)}
}
