package fights

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// Vector returns the numeric model inputs for a fight, keyed by the
// fight_features column names (see store.ModelFeatureColumns).
func Vector(f *Fight) map[string]float64 {
	ft := f.Features
	ratio := 0.0
	if ft.NWTotal > 0 {
		ratio = ft.NWDiff / ft.NWTotal
	}
	return map[string]float64{
		"game_minute":     ft.GameMinute,
		"nw_diff_k":       ft.NWDiff / 1000,
		"nw_ratio":        ratio,
		"level_diff":      ft.LevelDiff,
		"alive_blue":      float64(ft.AliveBlue),
		"alive_red":       float64(ft.AliveRed),
		"alive_diff":      float64(ft.AliveBlue - ft.AliveRed),
		"near_blue":       float64(ft.NearBlue),
		"near_red":        float64(ft.NearRed),
		"near_diff":       float64(ft.NearBlue - ft.NearRed),
		"ult_blue":        float64(ft.UltBlue),
		"ult_red":         float64(ft.UltRed),
		"ult_diff":        float64(ft.UltBlue - ft.UltRed),
		"hp_blue":         ft.HPBlue,
		"hp_red":          ft.HPRed,
		"hp_diff":         ft.HPBlue - ft.HPRed,
		"drakes_blue":     float64(ft.DrakesBlue),
		"drakes_red":      float64(ft.DrakesRed),
		"drake_diff":      float64(ft.DrakesBlue - ft.DrakesRed),
		"soul_point_blue": b2f(ft.SoulPointBlue),
		"soul_point_red":  b2f(ft.SoulPointRed),
		"towers_diff":     float64(ft.TowersDiff),
		"obj_up":          b2f(ft.ObjectiveUp != ""),
		"obj_drake_up":    b2f(ft.ObjectiveUp == "drake" || ft.ObjectiveUp == "elder"),
		"obj_baron_up":    b2f(ft.ObjectiveUp == "baron"),
		"zone_blue_half":  b2f(ft.BlueHalf),
		"zone_pit":        b2f(ft.Pit),
	}
}
