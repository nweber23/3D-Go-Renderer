package renderer

import (
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg" // stdlib decoders only: no third-party image libraries
	_ "image/png"
	"io"
	"os"

	"github.com/go-gl/gl/v4.1-core/gl"
)

// DecodeTexture reads a PNG or JPEG with the standard library and flips it
// to OpenGL's bottom-up convention. It touches no GL state, so it may run on
// any goroutine.
func DecodeTexture(path string) (*image.NRGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("texture: %w", err)
	}
	defer f.Close()
	nrgba, err := DecodeImage(f)
	if err != nil {
		return nil, fmt.Errorf("texture %s: %w", path, err)
	}
	return nrgba, nil
}

// DecodeImage is DecodeTexture for an already open image.
func DecodeImage(r io.Reader) (*image.NRGBA, error) {
	src, _, err := image.Decode(r)
	if err != nil {
		return nil, err
	}

	b := src.Bounds()
	nrgba := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(nrgba, nrgba.Bounds(), src, b.Min, draw.Src)
	flipVertical(nrgba)
	return nrgba, nil
}

// IsGrayscale reports whether a sample of the image's pixels are all gray. A
// gray "bump" map holds heights, which cannot be used as a normal map.
func IsGrayscale(img *image.NRGBA) bool {
	step := max(len(img.Pix)/4/4096, 1) * 4
	for i := 0; i+2 < len(img.Pix); i += step {
		if img.Pix[i] != img.Pix[i+1] || img.Pix[i] != img.Pix[i+2] {
			return false
		}
	}
	return true
}

// UploadTexture uploads a decoded image with mipmaps and trilinear filtering
// and returns the GL texture name. Set srgb for colors and leave it unset for
// data such as normal maps.
func UploadTexture(nrgba *image.NRGBA, srgb bool) uint32 {
	format := int32(gl.RGBA8)
	if srgb {
		format = gl.SRGB8_ALPHA8
	}
	var tex uint32
	gl.GenTextures(1, &tex)
	gl.BindTexture(gl.TEXTURE_2D, tex)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.REPEAT)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.REPEAT)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR)
	gl.TexImage2D(gl.TEXTURE_2D, 0, format,
		int32(nrgba.Rect.Dx()), int32(nrgba.Rect.Dy()), 0,
		gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(nrgba.Pix))
	gl.GenerateMipmap(gl.TEXTURE_2D)
	gl.BindTexture(gl.TEXTURE_2D, 0)
	return tex
}

func flipVertical(img *image.NRGBA) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	stride := img.Stride
	tmp := make([]byte, w*4)
	for y := 0; y < h/2; y++ {
		top := img.Pix[y*stride : y*stride+w*4]
		bot := img.Pix[(h-1-y)*stride : (h-1-y)*stride+w*4]
		copy(tmp, top)
		copy(top, bot)
		copy(bot, tmp)
	}
}

// DeleteTexture frees a texture created by LoadTexture.
func DeleteTexture(tex uint32) { gl.DeleteTextures(1, &tex) }
