package main

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The render tests draw real frames with the built program and compare small
// thumbnails of them with the ones in testdata. They need a display, so they
// only run when asked to:
//
//	SCOP_RENDER_TEST=1 go test -run Render ./cmd/scop
//
// Add SCOP_UPDATE_GOLDEN=1 to accept the current output.
const (
	thumbSize = 64
	// tolerance is the mean channel difference allowed, which absorbs the
	// anti-aliasing and rounding differences between GPU drivers.
	tolerance = 3.0
)

func TestRender(t *testing.T) {
	if os.Getenv("SCOP_RENDER_TEST") == "" {
		t.Skip("set SCOP_RENDER_TEST=1 to render frames")
	}
	bin := filepath.Join(t.TempDir(), "scop.exe") // the suffix is harmless elsewhere
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}

	cases := []struct {
		name   string
		frames int // the demo fades to texture from a third to two thirds
		args   []string
	}{
		// The logo is edge-on at rest; these speeds turn it a quarter by
		// the frame that is compared.
		{"logo_faces", 1, []string{"-speed", "-47.12"}},
		{"logo_textured", 60, []string{"-speed", "-1.178"}},
		{"teapot_smooth", 1, []string{"-shade", "1", "-smooth", "../../models/teapot.obj"}},
		{"glass", 1, []string{"testdata/glass.obj"}},
		{"cutout", 60, []string{"testdata/cutout.obj"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			args := append([]string{"-width", "256", "-height", "256", "-speed", "0", "-vsync=false",
				"-record", dir, "-frames", fmt.Sprint(c.frames)}, c.args...)
			if out, err := exec.Command(bin, args...).CombinedOutput(); err != nil {
				t.Fatalf("scop: %v\n%s", err, out)
			}
			// Frame 39 of 60 is the fully textured one.
			frame := 0
			if c.frames > 1 {
				frame = c.frames*2/3 - 1
			}
			got := thumbnail(t, filepath.Join(dir, fmt.Sprintf("f%04d.png", frame)))

			golden := filepath.Join("testdata", c.name+".png")
			if os.Getenv("SCOP_UPDATE_GOLDEN") != "" {
				write(t, golden, got)
				return
			}
			if d := difference(got, thumbnail(t, golden)); d > tolerance {
				kept := filepath.Join(os.TempDir(), "scop_"+c.name+".png")
				write(t, kept, got)
				t.Errorf("differs from %s by %.2f, got frame saved to %s", golden, d, kept)
			}
		})
	}
}

// thumbnail averages a PNG down to thumbSize pixels square.
func thumbnail(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	b := src.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, thumbSize, thumbSize))
	for y := range thumbSize {
		for x := range thumbSize {
			var r, g, bl, n uint32
			for sy := y * b.Dy() / thumbSize; sy < (y+1)*b.Dy()/thumbSize; sy++ {
				for sx := x * b.Dx() / thumbSize; sx < (x+1)*b.Dx()/thumbSize; sx++ {
					cr, cg, cb, _ := src.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					r, g, bl, n = r+cr>>8, g+cg>>8, bl+cb>>8, n+1
				}
			}
			p := out.Pix[out.PixOffset(x, y):]
			p[0], p[1], p[2], p[3] = uint8(r/n), uint8(g/n), uint8(bl/n), 255
		}
	}
	return out
}

func difference(a, b *image.NRGBA) float64 {
	sum := 0.0
	for i := range a.Pix {
		sum += math.Abs(float64(a.Pix[i]) - float64(b.Pix[i]))
	}
	return sum / float64(len(a.Pix)*3/4) // alpha never differs
}

func write(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
