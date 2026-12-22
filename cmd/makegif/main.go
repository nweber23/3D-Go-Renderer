// Command makegif turns the PNG frames written by scop -record into a looping
// GIF, so the README clips need no external tools.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"slices"
)

const sourceFPS = 30 // the fixed timestep of scop -record

// ditherSpread is how far, in color levels, ordered dithering may push a
// pixel. The pattern is fixed in place, so still areas stay still.
const ditherSpread = 20

var bayer = [4][4]int{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}

// dither offsets a color by the threshold for its position.
func dither(p []uint8, x, y int) [3]uint8 {
	d := (2*bayer[y&3][x&3] - 15) * ditherSpread / 32
	var out [3]uint8
	for c := range out {
		out[c] = uint8(min(max(int(p[c])+d, 0), 255))
	}
	return out
}

func main() {
	log.SetFlags(0)
	width := flag.Int("width", 320, "output width in pixels")
	fps := flag.Int("fps", 12, "output frames per second")
	colors := flag.Int("colors", 64, "palette size, 2 to 256")
	flag.Parse()
	if flag.NArg() != 2 || *width < 1 || *fps < 1 || *fps > sourceFPS || *colors < 2 || *colors > 256 {
		log.Fatal("usage: makegif [flags] framedir out.gif")
	}
	if err := run(flag.Arg(0), flag.Arg(1), *width, *fps, *colors); err != nil {
		log.Fatalf("makegif: %v", err)
	}
}

func run(dir, out string, width, fps, colors int) error {
	names, err := filepath.Glob(filepath.Join(dir, "f*.png"))
	if err != nil || len(names) == 0 {
		return fmt.Errorf("no frames in %s", dir)
	}
	var frames []*image.RGBA
	for i := 0; i*sourceFPS/fps < len(names); i++ {
		img, err := readPNG(names[i*sourceFPS/fps])
		if err != nil {
			return err
		}
		frames = append(frames, resize(img, width))
	}

	f, err := os.Create(out)
	if err != nil {
		return err
	}
	err = gif.EncodeAll(f, animate(frames, fps, colors))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

func readPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return png.Decode(f)
}

// resize scales to the given width by averaging the source pixels that fall
// into each destination pixel.
func resize(src image.Image, width int) *image.RGBA {
	b := src.Bounds()
	in := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(in, in.Bounds(), src, b.Min, draw.Src)
	width = min(width, b.Dx())
	height := max(b.Dy()*width/b.Dx(), 1)
	out := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		y0, y1 := y*b.Dy()/height, (y+1)*b.Dy()/height
		for x := range width {
			x0, x1 := x*b.Dx()/width, (x+1)*b.Dx()/width
			var sum [4]int
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					p := in.Pix[in.PixOffset(sx, sy):]
					for c := range sum {
						sum[c] += int(p[c])
					}
				}
			}
			n := (y1 - y0) * (x1 - x0)
			p := out.Pix[out.PixOffset(x, y):]
			for c := range sum {
				p[c] = uint8((sum[c] + n/2) / n)
			}
		}
	}
	return out
}

// animate maps the frames onto one shared palette. After the first frame,
// unchanged pixels are transparent, which compresses far better.
func animate(frames []*image.RGBA, fps, colors int) *gif.GIF {
	palette := medianCut(frames, colors-1)
	clear := uint8(len(palette))
	palette = append(palette, color.RGBA{})

	anim := &gif.GIF{}
	cache := map[[3]uint8]uint8{}
	nearest := func(c [3]uint8) uint8 {
		idx, ok := cache[c]
		if !ok {
			idx = uint8(palette[:clear].Index(color.RGBA{c[0], c[1], c[2], 255}))
			cache[c] = idx
		}
		return idx
	}
	var shown []uint8
	for n, frame := range frames {
		img := image.NewPaletted(frame.Rect, palette)
		for i := range img.Pix {
			p := frame.Pix[i*4:]
			key := [3]uint8{p[0], p[1], p[2]}
			idx := nearest(key)
			// Colors the palette holds exactly, such as the background,
			// are left clean.
			if c := palette[idx].(color.RGBA); c.R != key[0] || c.G != key[1] || c.B != key[2] {
				idx = nearest(dither(p, i%img.Stride, i/img.Stride))
			}
			img.Pix[i] = idx
		}
		full := slices.Clone(img.Pix)
		for i := range shown {
			if img.Pix[i] == shown[i] {
				img.Pix[i] = clear
			}
		}
		shown = full
		anim.Image = append(anim.Image, img)
		// Delays are whole centiseconds; spread the rounding over the clip.
		anim.Delay = append(anim.Delay, (n+1)*100/fps-n*100/fps)
		anim.Disposal = append(anim.Disposal, gif.DisposalNone)
	}
	return anim
}

// medianCut picks up to n colors by repeatedly splitting the box of sampled
// pixels that has the widest channel.
func medianCut(frames []*image.RGBA, n int) color.Palette {
	var pixels [][3]uint8
	for _, f := range frames {
		for i := 0; i < len(f.Pix); i += 4 * 7 { // every 7th pixel is plenty
			pixels = append(pixels, [3]uint8{f.Pix[i], f.Pix[i+1], f.Pix[i+2]})
		}
	}
	boxes := [][][3]uint8{pixels}
	for len(boxes) < n {
		best, channel, spread := -1, 0, 0
		for b, box := range boxes {
			for c := range 3 {
				lo, hi := uint8(255), uint8(0)
				for _, p := range box {
					lo, hi = min(lo, p[c]), max(hi, p[c])
				}
				if s := int(hi) - int(lo); s > spread {
					best, channel, spread = b, c, s
				}
			}
		}
		if best < 0 {
			break // every box is a single color
		}
		box := boxes[best]
		slices.SortFunc(box, func(a, b [3]uint8) int { return int(a[channel]) - int(b[channel]) })
		// Cut at the median, moved so equal values stay on one side.
		cut := len(box) / 2
		for cut > 0 && box[cut-1][channel] == box[cut][channel] {
			cut--
		}
		if cut == 0 {
			for box[cut][channel] == box[0][channel] {
				cut++
			}
		}
		boxes[best] = box[:cut]
		boxes = append(boxes, box[cut:])
	}

	palette := make(color.Palette, 0, len(boxes)+1)
	for _, box := range boxes {
		var sum [3]int
		for _, p := range box {
			for c := range 3 {
				sum[c] += int(p[c])
			}
		}
		k := len(box)
		palette = append(palette, color.RGBA{uint8(sum[0] / k), uint8(sum[1] / k), uint8(sum[2] / k), 255})
	}
	return palette
}
