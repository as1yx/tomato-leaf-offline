// Package model runs the two stage tomato leaf classifier.
//
// Stage one (tomato.onnx) decides whether a leaf is unhealthy, stage two
// (symptoms.onnx) splits an unhealthy leaf into wilt or lesion. The rules
// follow HANDOFF.md exactly.
package model

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"tomato.local/server/internal/ort"
)

// Decision thresholds of the cascade.
const (
	UnhealthyThreshold = 0.38
	LesionThreshold    = 0.50
)

// Labels of the classifier.
const (
	LabelHealthy = "healthy"
	LabelWilt    = "wilt"
	LabelLesion  = "lesion"
)

// Result is the outcome of one cascade run.
type Result struct {
	Engine      string
	Label       string
	Unhealthy   float64
	Lesion      *float64
	HealthScore float64
	Logits      [2]float64
	SymptomLog  *[2]float64
	SecondStage bool
}

// Cascade owns the two ONNX sessions and reuses them for every request.
type Cascade struct {
	rt       *ort.Runtime
	health   *ort.Session
	symptoms *ort.Session
	opts     *ort.SessionOptions
}

// Options describes where the two PC models live.
type Options struct {
	HealthModel  string
	SymptomModel string
	Threads      int
}

// Load creates the sessions and verifies both model files.
func Load(rt *ort.Runtime, opts Options) (*Cascade, error) {
	if opts.Threads <= 0 {
		opts.Threads = 4
	}
	for _, path := range []string{opts.HealthModel, opts.SymptomModel} {
		if _, err := os.Stat(path); err != nil {
			return nil, fmt.Errorf("%w: %v", ort.ErrModelUnavailable, err)
		}
	}
	env, err := rt.NewEnv(ort.LogLevelWarning, "tomato")
	if err != nil {
		return nil, err
	}
	so, err := env.NewSessionOptions()
	if err != nil {
		env.Close()
		return nil, err
	}
	if err := so.SetIntraOpNumThreads(opts.Threads); err != nil {
		so.Close()
		env.Close()
		return nil, err
	}
	if err := so.SetGraphOptimizationLevel(ort.GraphOptAll); err != nil {
		so.Close()
		env.Close()
		return nil, err
	}
	health, err := env.NewSession(opts.HealthModel, so)
	if err != nil {
		so.Close()
		env.Close()
		return nil, err
	}
	symptoms, err := env.NewSession(opts.SymptomModel, so)
	if err != nil {
		health.Close()
		so.Close()
		env.Close()
		return nil, err
	}
	return &Cascade{rt: rt, health: health, symptoms: symptoms, opts: so}, nil
}

// Close releases both sessions.
func (c *Cascade) Close() {
	if c.health != nil {
		c.health.Close()
		c.health = nil
	}
	if c.symptoms != nil {
		c.symptoms.Close()
		c.symptoms = nil
	}
	if c.opts != nil {
		c.opts.Close()
		c.opts = nil
	}
}

// ErrBadTensor is returned when the input tensor has the wrong size.
var ErrBadTensor = errors.New("input tensor must contain 150528 bytes")

// Infer runs the cascade on a uint8 CHW tensor of 3x224x224 samples.
func (c *Cascade) Infer(chw []byte) (Result, error) {
	if len(chw) != 3*224*224 {
		return Result{}, ErrBadTensor
	}
	input := make([]float32, len(chw))
	for i, b := range chw {
		input[i] = float32(b)
	}
	shape := []int64{1, 3, 224, 224}

	logits, err := c.health.RunFloat32("rgb", shape, input, "logits")
	if err != nil {
		return Result{}, fmt.Errorf("stage one failed: %w", err)
	}
	if len(logits) < 2 {
		return Result{}, errors.New("stage one returned an unexpected output size")
	}
	p, err := softmax(float64(logits[0]), float64(logits[1]))
	if err != nil {
		return Result{}, err
	}
	res := Result{
		Engine:      "onnx-cpu",
		Unhealthy:   p,
		HealthScore: 1 - p,
		Logits:      [2]float64{float64(logits[0]), float64(logits[1])},
		Label:       LabelHealthy,
	}
	if p < UnhealthyThreshold {
		return res, nil
	}
	res.SecondStage = true
	second, err := c.symptoms.RunFloat32("rgb", shape, input, "logits")
	if err != nil {
		return Result{}, fmt.Errorf("stage two failed: %w", err)
	}
	if len(second) < 2 {
		return Result{}, errors.New("stage two returned an unexpected output size")
	}
	q, err := softmax(float64(second[0]), float64(second[1]))
	if err != nil {
		return Result{}, err
	}
	res.SymptomLog = &[2]float64{float64(second[0]), float64(second[1])}
	res.Lesion = &q
	if q >= LesionThreshold {
		res.Label = LabelLesion
	} else {
		res.Label = LabelWilt
	}
	return res, nil
}

// softmax converts two logits into the probability of the second class.
func softmax(a, b float64) (float64, error) {
	if math.IsNaN(a) || math.IsNaN(b) || math.IsInf(a, 0) || math.IsInf(b, 0) {
		return 0, errors.New("model produced a non finite logit")
	}
	peak := math.Max(a, b)
	e0 := math.Exp(a - peak)
	e1 := math.Exp(b - peak)
	sum := e0 + e1
	if sum == 0 {
		return 0, errors.New("model produced a degenerate distribution")
	}
	return e1 / sum, nil
}

// HealthModelPath and SymptomModelPath resolve the standard model layout
// inside a runtime root directory.
func HealthModelPath(root string) string {
	return filepath.Join(root, "models", "pc", "tomato.onnx")
}

// SymptomModelPath resolves the stage two model.
func SymptomModelPath(root string) string {
	return filepath.Join(root, "models", "pc", "symptoms.onnx")
}
