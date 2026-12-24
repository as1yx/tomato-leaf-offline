package model

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"tomato.local/server/internal/vision"
)

// TestSampleImagesMatchReferenceScores runs the whole Go pipeline on the
// three original images and compares the scores with the recorded
// reference values. The reference tensors themselves match exactly, the
// self decoded images may differ slightly because the Go JPEG decoder
// uses a different chroma upsample than libjpeg.
func TestSampleImagesMatchReferenceScores(t *testing.T) {
	root := runtimeRoot(t)
	recorded := loadRecorded(t, root)
	rt := openRuntime(t)
	cascade, err := Load(rt, Options{
		HealthModel:  HealthModelPath(root),
		SymptomModel: SymptomModelPath(root),
	})
	if err != nil {
		t.Fatalf("cannot load models: %v", err)
	}
	defer cascade.Close()

	manifestRaw, err := os.ReadFile(filepath.Join(root, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Samples []struct {
			Path string `json:"path"`
			ID   string `json:"id"`
		} `json:"samples"`
	}
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatal(err)
	}
	for _, sample := range manifest.Samples {
		data, err := os.ReadFile(filepath.Join(root, sample.Path))
		if err != nil {
			t.Fatal(err)
		}
		img, err := vision.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		tensor := vision.Preprocess(img)
		got, err := cascade.Infer(tensor)
		if err != nil {
			t.Fatal(err)
		}
		want := recorded[sample.ID]
		if want.Label != got.Label {
			t.Errorf("%s: label %q, want %q", sample.ID, got.Label, want.Label)
		}
		diff := math.Abs(got.Unhealthy - want.Unhealthy)
		line := sample.ID + ": unhealthy=" + format(got.Unhealthy) + " (ref " + format(want.Unhealthy) + ", diff " + format(diff) + ")"
		if want.Lesion != nil && got.Lesion != nil {
			ldiff := math.Abs(*got.Lesion - *want.Lesion)
			line += " lesion=" + format(*got.Lesion) + " (ref " + format(*want.Lesion) + ", diff " + format(ldiff) + ")"
			if ldiff > 0.005 {
				t.Errorf("%s: lesion difference %g is too large", sample.ID, ldiff)
			}
		} else if (want.Lesion == nil) != (got.Lesion == nil) {
			t.Errorf("%s: lesion presence mismatch", sample.ID)
		}
		t.Log(line)
		if diff > 0.005 {
			t.Errorf("%s: unhealthy difference %g is too large", sample.ID, diff)
		}
	}
}

// format prints a float with a stable number of digits.
func format(v float64) string {
	return strconv.FormatFloat(v, 'f', 8, 64)
}
