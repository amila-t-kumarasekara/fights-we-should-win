package query

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"

	"fws/internal/fights"
	"fws/internal/model"
)

type Scenario struct {
	Team      string `json:"team"`
	GoldDelta int    `json:"gold_delta"`
	Nearby    int    `json:"nearby"`
	Ultimates int    `json:"ultimates"`
}
type Estimate struct {
	Baseline float64 `json:"baseline"`
	Adjusted float64 `json:"adjusted"`
}

func (s *Store) WhatIf(ctx context.Context, id string, in Scenario) (Estimate, error) {
	if s.Model == nil {
		return Estimate{}, errors.New("model unavailable")
	}
	var blue, red string
	var nb, nr, ub, ur, ab, ar int
	values := make([]float64, len(fights.FeatureNames))
	dest := []any{&blue, &red, &nb, &nr, &ub, &ur, &ab, &ar}
	for i := range values {
		dest = append(dest, &values[i])
	}
	err := s.DB.QueryRowContext(ctx, `SELECT blue_team_id,red_team_id,near_blue,near_red,ults_blue,ults_red,alive_blue,alive_red,`+
		strings.Join(fights.FeatureNames, ",")+` FROM fight_features JOIN fights USING(fight_id) JOIN games USING(game_id) WHERE fight_id=?`, id).Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return Estimate{}, ErrNotFound
	}
	if err != nil {
		return Estimate{}, err
	}
	if in.Team != blue && in.Team != red {
		return Estimate{}, ErrFilter
	}
	raw := map[string]float64{}
	for i, v := range values {
		raw[fights.FeatureNames[i]] = v
	}
	if in.Team == blue {
		return estimate(s.Model, in, raw, false, nb, ub, ab)
	}
	return estimate(s.Model, in, raw, true, nr, ur, ar)
}

// Always recompute from base features so gold × minute changes with gold.
// Ultimates and alive counts are sampled at different times.
func estimate(m *model.Model, in Scenario, raw map[string]float64, red bool, near, ults, alive int) (Estimate, error) {
	if in.GoldDelta < -10000 || in.GoldDelta > 10000 || in.Nearby < 0 || in.Nearby > alive || in.Ultimates < 0 || in.Ultimates > max(ults, alive) {
		return Estimate{}, ErrFilter
	}
	base, _, err := m.Score(raw)
	if err != nil {
		return Estimate{}, err
	}
	sign := 1.
	if red {
		sign = -1
	}
	raw["nw_diff_k"] += sign * float64(in.GoldDelta) / 1000
	raw["near_diff"] += sign * float64(in.Nearby-near)
	raw["ult_diff"] += sign * float64(in.Ultimates-ults)
	p, _, err := m.Score(raw)
	if err != nil || math.IsNaN(p) {
		return Estimate{}, ErrFilter
	}
	if red {
		base = 1 - base
		p = 1 - p
	}
	return Estimate{base, p}, nil
}
