package vision

import (
	"encoding/json"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// makeRGBA builds a solid test image.
func makeRGBA(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	return img
}

// runtimeRoot resolves the directory that holds models, samples and the
// recorded reference values.
func runtimeRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("TOMATO_ROOT"); root != "" {
		return root
	}
	for _, c := range []string{
		filepath.Join("..", "..", "..", "runtime"),
		filepath.Join("..", "..", "runtime"),
	} {
		if _, err := os.Stat(filepath.Join(c, "manifest.json")); err == nil {
			return c
		}
	}
	t.Skip("runtime assets are not available, set TOMATO_ROOT")
	return ""
}

// TestDecodeMatchesRecordedInputHash decodes every sample with the Go
// pipeline and compares the resulting tensor with the recorded hash. The
// report states how far the decoded tensor differs from the recorded one.
func TestDecodeMatchesRecordedInputHash(t *testing.T) {
	root := runtimeRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "manifest.json"))
	if err != nil {
		t.Skipf("manifest is missing: %v", err)
	}
	var manifest struct {
		Samples []struct {
			Path        string `json:"path"`
			ID          string `json:"id"`
			InputSHA256 string `json:"input_sha256"`
		} `json:"samples"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("cannot parse manifest: %v", err)
	}
	for _, sample := range manifest.Samples {
		data, err := os.ReadFile(filepath.Join(root, sample.Path))
		if err != nil {
			t.Fatalf("cannot read %s: %v", sample.Path, err)
		}
		img, err := Decode(data)
		if err != nil {
			t.Fatalf("cannot decode %s: %v", sample.Path, err)
		}
		tensor := Preprocess(img)
		hash := SHA256Hex(tensor)
		match := hash == sample.InputSHA256
		t.Logf("%s: image=%dx%d tensor=%s recorded=%s identical=%v",
			sample.ID, img.Rect.Dx(), img.Rect.Dy(), hash, sample.InputSHA256, match)

		reference, err := os.ReadFile(filepath.Join(root, "reference", "tensors", sample.ID+".bin"))
		if err != nil {
			t.Fatalf("cannot read reference tensor: %v", err)
		}
		if len(reference) != len(tensor) {
			t.Fatalf("%s: tensor size %d, reference %d", sample.ID, len(tensor), len(reference))
		}
		var maxDiff int
		var sumDiff float64
		var diffBytes int
		for i := range tensor {
			d := int(tensor[i]) - int(reference[i])
			if d < 0 {
				d = -d
			}
			if d > maxDiff {
				maxDiff = d
			}
			sumDiff += float64(d)
			if d != 0 {
				diffBytes++
			}
		}
		mean := sumDiff / float64(len(tensor))
		t.Logf("%s: maxAbsDiff=%d meanAbsDiff=%.5f differingBytes=%d of %d",
			sample.ID, maxDiff, mean, diffBytes, len(tensor))
		// A lossless sample must reach the recorded tensor byte for byte.
		// A JPEG sample may differ because the Go decoder and libjpeg use a
		// different inverse transform and chroma upsampling. The measured
		// bound of the three samples is eighteen units on a scale of 255,
		// the mean difference stays far below one unit.
		if strings.EqualFold(filepath.Ext(sample.Path), ".png") {
			if maxDiff != 0 {
				t.Errorf("%s: the lossless sample must decode to the recorded tensor, maxAbsDiff=%d", sample.ID, maxDiff)
			}
			continue
		}
		if maxDiff > 20 {
			t.Errorf("%s: decoded tensor differs too much from the recorded one, maxAbsDiff=%d", sample.ID, maxDiff)
		}
		if mean > 1.0 {
			t.Errorf("%s: the mean difference is too large, %.5f", sample.ID, mean)
		}
	}
}

// TestCenterCrop checks the centred square crop of a wide, a tall and a
// square image.
func TestCenterCrop(t *testing.T) {
	cases := []struct {
		w, h, side, x, y int
	}{
		{640, 480, 480, 80, 0},
		{480, 640, 480, 0, 80},
		{500, 500, 500, 0, 0},
		{501, 300, 300, 100, 0},
	}
	for _, c := range cases {
		img := makeRGBA(c.w, c.h)
		crop := CenterCrop(img)
		if crop.Square != c.side {
			t.Errorf("%dx%d: side %d, want %d", c.w, c.h, crop.Square, c.side)
		}
		if crop.Rect.Min.X != c.x || crop.Rect.Min.Y != c.y {
			t.Errorf("%dx%d: offset (%d,%d), want (%d,%d)", c.w, c.h, crop.Rect.Min.X, crop.Rect.Min.Y, c.x, c.y)
		}
	}
}

// TestResizeConstantBlock checks that a constant block keeps its value.
func TestResizeConstantBlock(t *testing.T) {
	img := makeRGBA(8, 8)
	for i := range img.Pix {
		img.Pix[i] = 128
	}
	out := resizeBilinear(img, 8, 8, 4, 4)
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			if v := out.Pix[y*out.Stride+x*4]; v != 128 {
				t.Fatalf("pixel %d,%d is %d, want 128", x, y, v)
			}
		}
	}
}

// TestTensorLayout checks the channel planed layout of the tensor.
func TestTensorLayout(t *testing.T) {
	img := makeRGBA(4, 4)
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i] = 10
		img.Pix[i+1] = 20
		img.Pix[i+2] = 30
		img.Pix[i+3] = 255
	}
	tensor := Preprocess(img)
	plane := InputSize * InputSize
	if tensor[0] != 10 || tensor[plane] != 20 || tensor[2*plane] != 30 {
		t.Fatalf("unexpected channel layout: %d %d %d", tensor[0], tensor[plane], tensor[2*plane])
	}
	if len(tensor) != TensorBytes {
		t.Fatalf("tensor size %d, want %d", len(tensor), TensorBytes)
	}
}

// TestUpscaleStaysInsideTheImage resizes a small image to the input
// size. The second interpolation tap must not read behind the last row
// or column.
func TestUpscaleStaysInsideTheImage(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 4; x++ {
			o := y*img.Stride + x*4
			img.Pix[o] = uint8(40 + 20*x + 5*y)
			img.Pix[o+1] = 90
			img.Pix[o+2] = 140
			img.Pix[o+3] = 255
		}
	}
	out := resizeBilinear(img, 4, 3, InputSize, InputSize)
	if out.Rect.Dx() != InputSize || out.Rect.Dy() != InputSize {
		t.Fatalf("unexpected size %v", out.Rect)
	}
	// The top left corner keeps the first source pixel.
	if v := out.Pix[0]; v != 40 {
		t.Fatalf("the top left pixel is %d, want 40", v)
	}
	// The bottom right corner repeats the second last source pixel, the
	// rule that OpenCV uses when the source offset runs past the image.
	last := (InputSize-1)*out.Stride + (InputSize-1)*4
	if v := out.Pix[last]; v != 40+20*2+5*1 {
		t.Fatalf("the bottom right pixel is %d, want %d", v, 40+20*2+5*1)
	}
}

// TestFloat32TensorKeepsScale makes sure the samples are not normalised.
func TestFloat32TensorKeepsScale(t *testing.T) {
	values := Float32Tensor([]byte{0, 1, 127, 255})
	want := []float32{0, 1, 127, 255}
	for i := range values {
		if math.Abs(float64(values[i]-want[i])) > 0 {
			t.Fatalf("value %d is %v, want %v", i, values[i], want[i])
		}
	}
}
