// Package vision decodes images and reproduces the reference preprocessing
// pipeline described in HANDOFF.md: EXIF orientation, RGB, centred square
// crop, 224x224 bilinear resize and a CHW uint8 tensor.
package vision

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
)

// InputSize is the square edge length expected by both ONNX models.
const InputSize = 224

// TensorBytes is the size of one uint8 CHW tensor (3*224*224).
const TensorBytes = 3 * InputSize * InputSize

// ErrUnsupportedImage is returned for bytes that are not a supported image.
var ErrUnsupportedImage = errors.New("unsupported or corrupt image")

// Decode decodes JPEG or PNG bytes into a tightly packed RGBA image and
// applies the EXIF orientation of the source file, mirroring
// PIL.ImageOps.exif_transpose(...).convert("RGB").
func Decode(data []byte) (*image.RGBA, error) {
	if len(data) == 0 {
		return nil, ErrUnsupportedImage
	}
	orientation := exifOrientation(data)
	var src image.Image
	switch {
	case isPNG(data):
		dec, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrUnsupportedImage, err)
		}
		src = dec
	case isJPEG(data):
		dec, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrUnsupportedImage, err)
		}
		src = dec
	default:
		return nil, ErrUnsupportedImage
	}
	rgba := toRGBA(src)
	return applyOrientation(rgba, orientation), nil
}

func isPNG(data []byte) bool {
	return len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})
}

func isJPEG(data []byte) bool {
	return len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff
}

// toRGBA converts any decoded image to tightly packed RGBA rows.
func toRGBA(src image.Image) *image.RGBA {
	if c, ok := src.(*image.RGBA); ok && c.Stride == c.Rect.Dx()*4 {
		out := image.NewRGBA(c.Rect)
		copy(out.Pix, c.Pix)
		return out
	}
	b := src.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		row := out.Pix[y*out.Stride : (y+1)*out.Stride]
		for x := 0; x < b.Dx(); x++ {
			r, g, bb, a := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			i := x * 4
			row[i+0] = uint8(r >> 8)
			row[i+1] = uint8(g >> 8)
			row[i+2] = uint8(bb >> 8)
			row[i+3] = uint8(a >> 8)
		}
	}
	return out
}
