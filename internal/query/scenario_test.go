package query

import (
	"testing"

	"fws/internal/model"
)

func TestScenario(t *testing.T) {
	m := &model.Model{Features: []string{"nw_x_minute", "near_diff", "ult_diff"}, Mean: []float64{0, 0, 0}, Scale: []float64{1, 1, 1}, Coef: []float64{.1, 1, 1}, Interactions: map[string][2]string{"nw_x_minute": {"nw_diff_k", "minute"}}}
	for _, red := range []bool{true, false} {
		for _, in := range []Scenario{{Nearby: 3, Ultimates: 2, GoldDelta: 1000}, {Nearby: 4, Ultimates: 2}, {Nearby: 3, Ultimates: 3}} {
			e, err := estimate(m, in, map[string]float64{"nw_diff_k": 0, "minute": 10, "near_diff": 0, "ult_diff": 0}, red, 3, 2, 4)
			if err != nil || e.Baseline != .5 || e.Adjusted < .731 || e.Adjusted > .732 {
				t.Fatal(err, e)
			}
		}
	}
	if _, err := estimate(m, Scenario{Nearby: 5}, nil, false, 3, 2, 4); err != ErrFilter {
		t.Fatal("accepted impossible setup")
	}
}
