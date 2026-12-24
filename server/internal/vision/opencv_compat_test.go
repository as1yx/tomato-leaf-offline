package vision

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// pythonArtifacts locates the artefacts that reference/infer.py produces
// through Pillow and OpenCV. The test is skipped when they are missing.
func pythonArtifacts(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("TOMATO_PYREF")
	if dir == "" {
		for _, c := range []string{
			filepath.Join("..", "..", "..", "vendor", "pyref"),
			filepath.Join("..", "..", "vendor", "pyref"),
		} {
			if _, err := os.Stat(filepath.Join(c, "healthy_crop.rgb")); err == nil {
				return c
			}
		}
		t.Skip("python reference artefacts are not available, set TOMATO_PYREF")
	}
	return dir
}

// TestResizeMatchesOpenCV resizes the very same crop that Pillow produced
// and compares the result with the OpenCV output of reference/infer.py.
func TestResizeMatchesOpenCV(t *testing.T) {
	dir := pythonArtifacts(t)
	for _, name := range []string{"healthy", "lesion"} {
		raw, err := os.ReadFile(filepath.Join(dir, name+"_crop.rgb"))
		if err != nil {
			t.Fatal(err)
		}
		shapeRaw, err := os.ReadFile(filepath.Join(dir, name+"_crop.shape"))
		if err != nil {
			t.Fatal(err)
		}
		parts := strings.Fields(string(shapeRaw))
		w, _ := strconv.Atoi(parts[0])
		h, _ := strconv.Atoi(parts[1])
		pil := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				i := (y*w + x) * 3
				o := y*pil.Stride + x*4
				pil.Pix[o] = raw[i]
				pil.Pix[o+1] = raw[i+1]
				pil.Pix[o+2] = raw[i+2]
				pil.Pix[o+3] = 255
			}
		}
		cv2out, err := os.ReadFile(filepath.Join(dir, name+"_cv2resize.chw"))
		if err != nil {
			t.Fatal(err)
		}
		for _, variant := range []struct {
			label string
			v     resizeVariant
		}{
			{"truncate", variantTruncate},
			{"round", variantRound},
			{"roundWeight", variantRoundWeight},
			{"roundBoth", variantRoundBoth},
		} {
			scaled := resizeBilinearVariant(pil, w, h, InputSize, InputSize, variant.v)
			tensor := toCHW(scaled)
			maxDiff := 0
			diffBytes := 0
			for i := range tensor {
				d := int(tensor[i]) - int(cv2out[i])
				if d < 0 {
					d = -d
				}
				if d > maxDiff {
					maxDiff = d
				}
				if d != 0 {
					diffBytes++
				}
			}
			t.Logf("%s resize vs opencv (%s): maxDiff=%d diffBytes=%d of %d", name, variant.label, maxDiff, diffBytes, len(tensor))
			if maxDiff > 1 {
				t.Errorf("%s variant %s differs from OpenCV by %d", name, variant.label, maxDiff)
			}
		}
	}
}

// TestDecodeDiffersFromPillowByChroma documents the known difference
// between the Go JPEG decoder and the libjpeg decoder of Pillow: the Go
// decoder uses a simple chroma upsample, Pillow uses the triangle filter.
func TestDecodeDiffersFromPillowByChroma(t *testing.T) {
	dir := pythonArtifacts(t)
	root := runtimeRoot(t)
	for _, name := range []string{"healthy", "lesion"} {
		raw, err := os.ReadFile(filepath.Join(dir, name+"_crop.rgb"))
		if err != nil {
			t.Fatal(err)
		}
		shapeRaw, err := os.ReadFile(filepath.Join(dir, name+"_crop.shape"))
		if err != nil {
			t.Fatal(err)
		}
		parts := strings.Fields(string(shapeRaw))
		w, _ := strconv.Atoi(parts[0])
		h, _ := strconv.Atoi(parts[1])
		data, err := os.ReadFile(filepath.Join(root, "samples", name+".jpg"))
		if err != nil {
			t.Fatal(err)
		}
		dec, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		rgba := toRGBA(dec)
		maxDiff := 0
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				for c := 0; c < 3; c++ {
					d := int(rgba.Pix[y*rgba.Stride+x*4+c]) - int(raw[(y*w+x)*3+c])
					if d < 0 {
						d = -d
					}
					if d > maxDiff {
						maxDiff = d
					}
				}
			}
		}
		t.Logf("%s: go jpeg decode vs pillow decode maxDiff=%d", name, maxDiff)
		if maxDiff > 24 {
			t.Errorf("%s: decoded image differs too much from the Pillow decode", name)
		}
	}
}
