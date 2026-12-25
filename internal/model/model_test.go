package model

import (
	"math"
	"testing"
)

func TestScoreContributionsSumToLogit(t *testing.T) {
	m := &Model{
		Features:     []string{"a", "b", "a_x_b"},
		Interactions: map[string][2]string{"a_x_b": {"a", "b"}},
		Mean:         []float64{0, 1, 0},
		Scale:        []float64{1, 2, 1},
		Coef:         []float64{0.5, -1, 0.25},
		Intercept:    0.1,
	}
	p, cs, err := m.Score(map[string]float64{"a": 2, "b": 3})
	if err != nil {
		t.Fatal(err)
	}
	z := m.Intercept
	for _, c := range cs {
		z += c.Contrib
	}
	if math.Abs(p-1/(1+math.Exp(-z))) > 1e-12 {
		t.Fatalf("p %v does not match contributions", p)
	}
	// 0.1 + 0.5*2 - 1*(3-1)/2 + 0.25*6 = 1.6
	if math.Abs(z-1.6) > 1e-12 {
		t.Fatalf("logit %v, want 1.6", z)
	}
	if _, _, err := m.Score(map[string]float64{"a": 1}); err == nil {
		t.Fatal("want error for missing feature")
	}
}

func TestLoadShippedModel(t *testing.T) {
	m, err := Load("../../model/model.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Features) == 0 || m.Version == "" {
		t.Fatal("empty model")
	}
}
