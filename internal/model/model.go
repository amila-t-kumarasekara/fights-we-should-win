// Package model loads the logistic-regression win model exported by
// training/train.py and scores fights with per-feature contributions.
package model

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
)

// Model is the exported logistic regression on standardized features.
// p(blue wins) = sigmoid(intercept + sum_i coef_i * (x_i - mean_i) / scale_i)
type Model struct {
	Version   string             `json:"version"`
	Features  []string           `json:"features"`
	Labels    map[string]string  `json:"labels"`
	Mean      []float64          `json:"mean"`
	Scale     []float64          `json:"scale"`
	Coef      []float64          `json:"coef"`
	Intercept float64            `json:"intercept"`
	Metrics   map[string]any     `json:"metrics"`
	Baseline  map[string]float64 `json:"baseline,omitempty"`
}

// Contribution is one feature's push on the log-odds, from blue's view.
type Contribution struct {
	Feature string  `json:"feature"`
	Label   string  `json:"label"`
	Value   float64 `json:"value"`
	Logit   float64 `json:"logit"`
}

// Load reads model.json.
func Load(path string) (*Model, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Model
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	n := len(m.Features)
	if len(m.Mean) != n || len(m.Scale) != n || len(m.Coef) != n {
		return nil, fmt.Errorf("model.json: feature arrays have different lengths")
	}
	return &m, nil
}

// Fallback is a gold-only model used before training has run.
func Fallback() *Model {
	return &Model{
		Version:  "fallback-gold-only",
		Features: []string{"nw_diff_k"},
		Labels:   map[string]string{"nw_diff_k": "Net-worth lead (k gold)"},
		Mean:     []float64{0}, Scale: []float64{1}, Coef: []float64{0.25},
	}
}

func sigmoid(z float64) float64 { return 1 / (1 + math.Exp(-z)) }

// Score returns p(blue wins) and contributions sorted by absolute size.
// Missing features are treated as their training mean (zero contribution).
func (m *Model) Score(x map[string]float64) (float64, []Contribution) {
	z := m.Intercept
	cs := make([]Contribution, 0, len(m.Features))
	for i, f := range m.Features {
		v, ok := x[f]
		if !ok {
			v = m.Mean[i]
		}
		s := m.Scale[i]
		if s == 0 {
			s = 1
		}
		c := m.Coef[i] * (v - m.Mean[i]) / s
		z += c
		label := m.Labels[f]
		if label == "" {
			label = f
		}
		cs = append(cs, Contribution{Feature: f, Label: label, Value: v, Logit: c})
	}
	sort.Slice(cs, func(i, j int) bool { return math.Abs(cs[i].Logit) > math.Abs(cs[j].Logit) })
	return sigmoid(z), cs
}
