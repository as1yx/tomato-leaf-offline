package vision

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

// TestDumpYCbCrPlanes writes the raw planes of a JPEG so that the
// upsampling behaviour can be compared with the libjpeg decoder.
func TestDumpYCbCrPlanes(t *testing.T) {
	root := runtimeRoot(t)
	dir := os.Getenv("TOMATO_DUMP")
	if dir == "" {
		t.Skip("set TOMATO_DUMP to a directory")
	}
	os.MkdirAll(dir, 0o755)
	for _, name := range []string{"healthy", "lesion"} {
		data, err := os.ReadFile(filepath.Join(root, "samples", name+".jpg"))
		if err != nil {
			t.Fatal(err)
		}
		dec, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		ycc, ok := dec.(*image.YCbCr)
		if !ok {
			t.Fatalf("%s is not YCbCr", name)
		}
		b := ycc.Bounds()
		h := binary.Write
		_ = h
		meta := []int{b.Dx(), b.Dy(), ycc.YStride, ycc.CStride, ycc.YOffset(0, 0), ycc.COffset(0, 0)}
		out, err := os.Create(filepath.Join(dir, name+"_planes.bin"))
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range meta {
			binary.Write(out, binary.LittleEndian, int32(v))
		}
		binary.Write(out, binary.LittleEndian, ycc.Y)
		binary.Write(out, binary.LittleEndian, ycc.Cb)
		binary.Write(out, binary.LittleEndian, ycc.Cr)
		out.Close()
		t.Logf("%s: %dx%d ratio=%v YStride=%d CStride=%d", name, b.Dx(), b.Dy(), ycc.SubsampleRatio, ycc.YStride, ycc.CStride)
	}
}
