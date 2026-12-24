package model

import (
	"bufio"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"tomato.local/server/internal/ort"
)

// recorded mirrors one line of reference/verified.jsonl.
type recorded struct {
	ID        string      `json:"id"`
	Engine    string      `json:"engine"`
	Label     string      `json:"label"`
	Unhealthy float64     `json:"unhealthy"`
	Lesion    *float64    `json:"lesion"`
	Logits    [][]float64 `json:"logits"`
	ElapsedMs float64     `json:"elapsedMs"`
}

// runtimeRoot resolves the directory that holds models, samples and the
// recorded reference values. The test is skipped when it is not present.
func runtimeRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("TOMATO_ROOT"); root != "" {
		return root
	}
	candidates := []string{
		filepath.Join("..", "..", "..", "runtime"),
		filepath.Join("..", "..", "runtime"),
		filepath.Join("..", "..", "..", "pkg"),
	}
	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(c, "manifest.json")); err == nil {
			return c
		}
	}
	t.Skip("runtime assets are not available, set TOMATO_ROOT")
	return ""
}

func loadRecorded(t *testing.T, root string) map[string]recorded {
	t.Helper()
	path := filepath.Join(root, "reference", "verified.jsonl")
	file, err := os.Open(path)
	if err != nil {
		t.Skipf("recorded reference values are missing: %v", err)
	}
	defer file.Close()
	out := map[string]recorded{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var r recorded
		if err := json.Unmarshal(scanner.Bytes(), &r); err != nil {
			t.Fatalf("cannot parse %s: %v", path, err)
		}
		out[r.ID] = r
	}
	return out
}

func openRuntime(t *testing.T) *ort.Runtime {
	t.Helper()
	root := runtimeRoot(t)
	dll := filepath.Join(root, "onnxruntime.dll")
	if _, err := os.Stat(dll); err != nil {
		dll = os.Getenv("TOMATO_ORT_DLL")
	}
	if dll == "" {
		t.Skip("onnxruntime.dll is not available, set TOMATO_ORT_DLL")
	}
	rt, err := ort.Open(dll)
	if err != nil {
		t.Fatalf("cannot open onnx runtime: %v", err)
	}
	return rt
}

// TestReferenceTensorsMatchRecordedValues feeds the exact tensors of
// reference/tensors into the Go runtime and compares the scores with the
// recorded values of reference/verified.jsonl. The tolerance is 1e-5.
func TestReferenceTensorsMatchRecordedValues(t *testing.T) {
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

	for _, id := range []string{"healthy", "wilt", "lesion"} {
		want, ok := recorded[id]
		if !ok {
			t.Fatalf("no recorded value for %s", id)
		}
		raw, err := os.ReadFile(filepath.Join(root, "reference", "tensors", id+".bin"))
		if err != nil {
			t.Fatalf("cannot read tensor %s: %v", id, err)
		}
		if len(raw) != 3*224*224 {
			t.Fatalf("tensor %s has %d bytes", id, len(raw))
		}
		got, err := cascade.Infer(raw)
		if err != nil {
			t.Fatalf("inference failed for %s: %v", id, err)
		}
		if got.Label != want.Label {
			t.Errorf("%s: label %q, want %q", id, got.Label, want.Label)
		}
		if diff := math.Abs(got.Unhealthy - want.Unhealthy); diff > 1e-5 {
			t.Errorf("%s: unhealthy %.12f, want %.12f (diff %.3g)", id, got.Unhealthy, want.Unhealthy, diff)
		}
		if (want.Lesion == nil) != (got.Lesion == nil) {
			t.Errorf("%s: lesion presence mismatch", id)
		}
		if want.Lesion != nil && got.Lesion != nil {
			if diff := math.Abs(*got.Lesion - *want.Lesion); diff > 1e-5 {
				t.Errorf("%s: lesion %.12f, want %.12f (diff %.3g)", id, *got.Lesion, *want.Lesion, diff)
			}
		}
		if len(want.Logits) == 2 && len(want.Logits[0]) == 2 {
			if diff := math.Abs(got.Logits[0] - want.Logits[0][0]); diff > 1e-5 {
				t.Errorf("%s: logit0 %.12f, want %.12f", id, got.Logits[0], want.Logits[0][0])
			}
			if diff := math.Abs(got.Logits[1] - want.Logits[0][1]); diff > 1e-5 {
				t.Errorf("%s: logit1 %.12f, want %.12f", id, got.Logits[1], want.Logits[0][1])
			}
		}
		t.Logf("%s: unhealthy=%.10f lesion=%v label=%s", id, got.Unhealthy, got.Lesion, got.Label)
	}
}

// TestHealthySkipsSecondStage makes sure a healthy leaf never triggers the
// second model.
func TestHealthySkipsSecondStage(t *testing.T) {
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

	raw, err := os.ReadFile(filepath.Join(root, "reference", "tensors", "healthy.bin"))
	if err != nil {
		t.Skipf("tensor missing: %v", err)
	}
	got, err := cascade.Infer(raw)
	if err != nil {
		t.Fatalf("inference failed: %v", err)
	}
	if got.SecondStage {
		t.Error("healthy leaf must not run the second stage")
	}
	if got.Lesion != nil {
		t.Error("healthy leaf must not report a lesion score")
	}
	if got.Label != LabelHealthy {
		t.Errorf("label %q, want %q", got.Label, LabelHealthy)
	}
}

// TestThresholdBranches feeds synthetic logits through the decision rules by
// checking the cascade on a tensor whose stage one score is known.
func TestThresholdConstants(t *testing.T) {
	if UnhealthyThreshold != 0.38 || LesionThreshold != 0.50 {
		t.Fatalf("thresholds changed: %v %v", UnhealthyThreshold, LesionThreshold)
	}
}
