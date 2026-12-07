package model

import (
	"math"
	"testing"
)

func TestScore(t *testing.T) {
	m := &Model{
		Features: []string{"a", "b"}, Mean: []float64{1, 0}, Scale: []float64{2, 1},
		Coef: []float64{1, -0.5}, Intercept: 0.1,
	}
	p, cs := m.Score(map[string]float64{"a": 5, "b": 1})
	// z = 0.1 + 1*(5-1)/2 - 0.5*1 = 1.6
	if want := 1 / (1 + math.Exp(-1.6)); math.Abs(p-want) > 1e-12 {
		t.Fatalf("p = %v, want %v", p, want)
	}
	if cs[0].Feature != "a" || cs[0].Logit != 2 {
		t.Errorf("largest contribution = %+v", cs[0])
	}
	// Missing features contribute nothing.
	if p0, _ := m.Score(map[string]float64{}); math.Abs(p0-1/(1+math.Exp(-0.1))) > 1e-12 {
		t.Errorf("p with missing features = %v", p0)
	}
}
