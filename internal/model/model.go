// Package model loads model.json (exported by training/train.py) and scores
// fights without Python. Every prediction splits into per-feature
// contributions in log-odds, relative to an average fight.
package model

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
)

type Model struct {
	Version      string               `json:"version"`
	Kind         string               `json:"kind"`
	Features     []string             `json:"features"`
	Labels       map[string]string    `json:"labels"`
	Interactions map[string][2]string `json:"interactions"`
	Mean         []float64            `json:"mean"`
	Scale        []float64            `json:"scale"`
	Coef         []float64            `json:"coef"`
	Intercept    float64              `json:"intercept"`
	TrainedOn    map[string]int       `json:"trained_on"`
	Holdout      json.RawMessage      `json:"holdout"`
}

type Contribution struct {
	Feature string  `json:"feature"`
	Label   string  `json:"label"`
	Value   float64 `json:"value"`
	Contrib float64 `json:"contrib"` // log-odds toward blue
}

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
		return nil, fmt.Errorf("model.json: %d features but %d/%d/%d mean/scale/coef", n, len(m.Mean), len(m.Scale), len(m.Coef))
	}
	return &m, nil
}

// Score returns P(blue wins) and contributions sorted by magnitude. raw
// holds base feature values by name; interactions are derived here.
func (m *Model) Score(raw map[string]float64) (float64, []Contribution, error) {
	z := m.Intercept
	out := make([]Contribution, 0, len(m.Features))
	for i, f := range m.Features {
		v, ok := raw[f]
		if !ok {
			pair, isInt := m.Interactions[f]
			if !isInt {
				return 0, nil, fmt.Errorf("missing feature %q", f)
			}
			v = raw[pair[0]] * raw[pair[1]]
		}
		c := m.Coef[i] * (v - m.Mean[i]) / m.Scale[i]
		z += c
		label := m.Labels[f]
		if label == "" {
			label = f
		}
		out = append(out, Contribution{Feature: f, Label: label, Value: v, Contrib: c})
	}
	sort.Slice(out, func(a, b int) bool { return math.Abs(out[a].Contrib) > math.Abs(out[b].Contrib) })
	return 1 / (1 + math.Exp(-z)), out, nil
}
