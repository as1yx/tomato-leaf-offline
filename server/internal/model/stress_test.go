package model

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tomato.local/server/internal/vision"
)

// TestRepeatedInferenceIsStable runs the whole pipeline many times. The
// binding must not fail when the goroutine stack moves between two calls
// of the runtime.
func TestRepeatedInferenceIsStable(t *testing.T) {
	root := runtimeRoot(t)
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
		Samples []struct{ Path string }
	}
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatal(err)
	}
	var tensors [][]byte
	for _, sample := range manifest.Samples {
		data, err := os.ReadFile(filepath.Join(root, sample.Path))
		if err != nil {
			t.Fatal(err)
		}
		img, err := vision.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		tensors = append(tensors, vision.Preprocess(img))
	}
	failures := 0
	for i := 0; i < 300; i++ {
		tensor := tensors[i%len(tensors)]
		if _, err := cascade.Infer(tensor); err != nil {
			failures++
			if failures == 1 {
				t.Errorf("run %d failed: %v", i, err)
			}
		}
	}
	if failures > 0 {
		t.Fatalf("%d of 300 runs failed", failures)
	}
}
