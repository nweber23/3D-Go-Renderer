package main

import (
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestRun(t *testing.T) {
	dir := t.TempDir()
	// Five 30 fps frames: the left half is always red, the right half changes.
	for n := range 5 {
		img := image.NewRGBA(image.Rect(0, 0, 8, 4))
		for y := range 4 {
			for x := range 8 {
				c := color.RGBA{200, 0, 0, 255}
				if x >= 4 {
					c = color.RGBA{0, uint8(n * 60), 0, 255}
				}
				img.SetRGBA(x, y, c)
			}
		}
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("f%04d.png", n)))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}

	out := filepath.Join(dir, "out.gif")
	if err := run(dir, out, 4, 15, 16); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 3 || g.Image[0].Rect.Dx() != 4 || g.Image[0].Rect.Dy() != 2 {
		t.Fatalf("%d frames of %v, want 3 of 4x2", len(g.Image), g.Image[0].Rect)
	}
	if r, _, _, a := g.Image[0].At(0, 0).RGBA(); r>>8 != 200 || a == 0 {
		t.Errorf("first frame left pixel: r=%d a=%d, want opaque red", r>>8, a)
	}
	if _, _, _, a := g.Image[1].At(0, 0).RGBA(); a != 0 {
		t.Error("an unchanged pixel should be transparent")
	}
}

func TestMedianCutSingleColor(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	if got := medianCut([]*image.RGBA{img}, 8); len(got) != 1 {
		t.Errorf("palette size %d, want 1", len(got))
	}
}
