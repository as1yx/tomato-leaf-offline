package vision

import (
	"crypto/sha256"
	"encoding/hex"
	"image"
)

// Crop describes the centred square crop that feeds the models.
type Crop struct {
	Rect   image.Rectangle
	Square int
}

// CenterCrop returns the centred square crop of the image following
// HANDOFF.md: the side is min(w, h) and the offset is floored.
func CenterCrop(src *image.RGBA) Crop {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	d := w
	if h < d {
		d = h
	}
	x := (w - d) / 2
	y := (h - d) / 2
	return Crop{Rect: image.Rect(x, y, x+d, y+d), Square: d}
}

// Preprocess produces the uint8 CHW tensor (3 planes of 224x224) that is fed
// to the ONNX models after conversion to float32. The values are raw uint8
// samples: no division by 255 and no repeated normalisation.
func Preprocess(src *image.RGBA) []byte {
	crop := CenterCrop(src)
	sub := image.NewRGBA(crop.Rect)
	for y := 0; y < crop.Square; y++ {
		from := (crop.Rect.Min.Y + y) * src.Stride
		copy(sub.Pix[y*sub.Stride:], src.Pix[from+crop.Rect.Min.X*4:from+crop.Rect.Max.X*4])
	}
	scaled := resizeBilinear(sub, crop.Square, crop.Square, InputSize, InputSize)
	return toCHW(scaled)
}

// toCHW packs RGBA pixels into three contiguous 224x224 planes.
func toCHW(src *image.RGBA) []byte {
	out := make([]byte, TensorBytes)
	plane := InputSize * InputSize
	for y := 0; y < InputSize; y++ {
		row := src.Pix[y*src.Stride : (y+1)*src.Stride]
		for x := 0; x < InputSize; x++ {
			i := x * 4
			out[y*InputSize+x] = row[i+0]
			out[plane+y*InputSize+x] = row[i+1]
			out[2*plane+y*InputSize+x] = row[i+2]
		}
	}
	return out
}

// Float32Tensor converts the uint8 CHW tensor into the float32 NCHW layout
// expected by both ONNX graphs, without rescaling the samples.
func Float32Tensor(chw []byte) []float32 {
	out := make([]float32, len(chw))
	for i, b := range chw {
		out[i] = float32(b)
	}
	return out
}

// SHA256Hex returns the lower case hex digest of a byte slice.
func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
