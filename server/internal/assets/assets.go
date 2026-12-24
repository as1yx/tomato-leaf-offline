// Package assets resolves the runtime files of the application: the two PC
// models, the three sample images and the recorded reference values.
package assets

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Root is the directory that holds models, samples and reference values.
type Root struct {
	Dir string
}

// New resolves a runtime root directory.
func New(dir string) Root {
	return Root{Dir: dir}
}

// ModelPath returns the path of a model relative to the runtime root.
func (r Root) ModelPath(rel string) string {
	return filepath.Join(r.Dir, filepath.FromSlash(rel))
}

// HealthModel is the first stage model.
func (r Root) HealthModel() string {
	return r.ModelPath("models/pc/tomato.onnx")
}

// SymptomModel is the second stage model.
func (r Root) SymptomModel() string {
	return r.ModelPath("models/pc/symptoms.onnx")
}

// BoardScript is the fixed RAM script of the board.
func (r Root) BoardScript() string {
	return r.ModelPath("reference/k230_direct_mirror.py")
}

// VerifiedFile holds the recorded reference values.
func (r Root) VerifiedFile() string {
	return r.ModelPath("reference/verified.jsonl")
}

// ManifestFile holds the checksum manifest.
func (r Root) ManifestFile() string {
	return r.ModelPath("manifest.json")
}

// SampleFile returns the path of a whitelisted sample image.
func (r Root) SampleFile(id string) (string, bool) {
	name, ok := sampleFiles[id]
	if !ok {
		return "", false
	}
	return r.ModelPath("samples/" + name), true
}

// SampleIDs lists the whitelisted sample identifiers.
func (r Root) SampleIDs() []string {
	return []string{"healthy", "wilt", "lesion"}
}

// sampleFiles is the fixed whitelist of sample images.
var sampleFiles = map[string]string{
	"healthy": "healthy.jpg",
	"wilt":    "wilt.png",
	"lesion":  "lesion.jpg",
}

// sampleNames maps the identifiers to the Chinese display names.
var sampleNames = map[string]string{
	"healthy": "健康叶片",
	"wilt":    "枯萎叶片",
	"lesion":  "病变叶片",
}

// Sample describes one of the three recorded samples.
type Sample struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Label       string      `json:"label"`
	ImageURL    string      `json:"imageUrl"`
	CropURL     string      `json:"cropUrl"`
	Replay      bool        `json:"replay"`
	Unhealthy   float64     `json:"unhealthy"`
	Lesion      *float64    `json:"lesion"`
	Logits      [][]float64 `json:"logits"`
	InputSHA256 string      `json:"inputSha256"`
}

// recorded mirrors one line of reference/verified.jsonl.
type recorded struct {
	ID        string      `json:"id"`
	Engine    string      `json:"engine"`
	Label     string      `json:"label"`
	Unhealthy float64     `json:"unhealthy"`
	Lesion    *float64    `json:"lesion"`
	Logits    [][]float64 `json:"logits"`
	InputSHA  string      `json:"input_sha256"`
}

// LoadSamples reads the recorded reference values and returns the three
// samples with their replay values.
func (r Root) LoadSamples() ([]Sample, error) {
	file, err := os.Open(r.VerifiedFile())
	if err != nil {
		return nil, fmt.Errorf("the recorded reference values are missing: %w", err)
	}
	defer file.Close()
	values := map[string]recorded{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var rec recorded
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			return nil, fmt.Errorf("cannot parse %s: %w", r.VerifiedFile(), err)
		}
		values[rec.ID] = rec
	}
	out := make([]Sample, 0, len(sampleFiles))
	for _, id := range r.SampleIDs() {
		rec, ok := values[id]
		if !ok {
			return nil, fmt.Errorf("no recorded value for %s", id)
		}
		out = append(out, Sample{
			ID:          id,
			Name:        sampleNames[id],
			Label:       rec.Label,
			ImageURL:    "/api/v1/samples/" + id + "/image",
			CropURL:     "/api/v1/samples/" + id + "/crop.png",
			Replay:      true,
			Unhealthy:   rec.Unhealthy,
			Lesion:      rec.Lesion,
			Logits:      rec.Logits,
			InputSHA256: rec.InputSHA,
		})
	}
	return out, nil
}

// LabelName maps a model label to its Chinese display name.
func LabelName(label string) string {
	switch label {
	case "healthy":
		return "健康"
	case "wilt":
		return "枯萎"
	case "lesion":
		return "病变"
	case "unhealthy":
		return "异常 · 细分失败"
	case "waiting":
		return "等待稳定"
	case "reframe":
		return "请重新取景"
	case "unavailable":
		return "识别不可用"
	default:
		return label
	}
}
