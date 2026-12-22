package main

import (
	"math"
	"testing"

	"scop/internal/mathgl"
)

func TestFaderReachesAndReverses(t *testing.T) {
	var f fader
	f.toggle()
	f.step(fadeDuration / 2)
	if f.value() != 0.5 {
		t.Fatalf("halfway value = %v, want 0.5", f.value())
	}
	f.step(fadeDuration)
	if f.mix != 1 {
		t.Fatalf("mix = %v, want clamped to 1", f.mix)
	}
	f.toggle()
	f.step(2 * fadeDuration)
	if f.mix != 0 {
		t.Fatalf("mix = %v, want clamped to 0", f.mix)
	}
}

func TestFrameStatsText(t *testing.T) {
	var s frameStats
	for range 5 {
		s.add(0.125, false)
	}
	if got := string(s.text); got != "FPS 8 / 125.00ms" {
		t.Errorf("text = %q", got)
	}
	if s.frames != 1 {
		t.Errorf("frames = %d, want 1 counted after the refresh", s.frames)
	}
}

func TestWorldAABBRotated(t *testing.T) {
	m := mathgl.RotateY(math.Pi / 2)
	lo, hi := worldAABB(&m, mathgl.Vec3{0, 0, 0}, mathgl.Vec3{1, 2, 3})
	want := [2]mathgl.Vec3{{0, 0, -1}, {3, 2, 0}}
	for a := 0; a < 3; a++ {
		if math.Abs(float64(lo[a]-want[0][a])) > 1e-5 || math.Abs(float64(hi[a]-want[1][a])) > 1e-5 {
			t.Fatalf("box = %v %v, want %v", lo, hi, want)
		}
	}
}

func TestUpRotation(t *testing.T) {
	for _, axis := range []string{"x", "y", "z"} {
		m, err := upRotation(axis)
		if err != nil {
			t.Fatal(err)
		}
		v := mathgl.Vec4{0, 0, 0, 1}
		v[int(axis[0]-'x')] = 1
		if got := m.MulVec4(v); math.Abs(float64(got[1]-1)) > 1e-5 {
			t.Errorf("-up %s maps its axis to %v, want +y", axis, got)
		}
	}
	if _, err := upRotation("w"); err == nil {
		t.Error("want an error for an unknown axis")
	}
}

func TestSortBackToFront(t *testing.T) {
	centers := []mathgl.Vec3{{0, 0, 1}, {0, 0, -5}, {0, 0, 3}}
	order := []int{0, 1, 2}
	m := mathgl.Identity()
	sortBackToFront(order, centers, &m, mathgl.Vec3{0, 0, 10})
	if order[0] != 1 || order[1] != 0 || order[2] != 2 {
		t.Errorf("order = %v, want [1 0 2]", order)
	}
}

func TestLoadFailureMessage(t *testing.T) {
	if got := string(loadFailure("some/dir/my-model.obj")); got != "FAILED TO LOAD MY-MODEL.OBJ" {
		t.Errorf("message = %q", got)
	}
}

func TestLight(t *testing.T) {
	l := defaultLight()
	want := mathgl.Vec3{0.4, 0.7, 0.6}.Normalize()
	if d := l.direction().Sub(want); d.Len() > 0.01 {
		t.Errorf("default direction = %v, want %v", l.direction(), want)
	}
	l.turn(0, 10)
	if got := l.direction(); got[1] < 0.999 {
		t.Errorf("pitch should clamp straight up, got %v", got)
	}
}
