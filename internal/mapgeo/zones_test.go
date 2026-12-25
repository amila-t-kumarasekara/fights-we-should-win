package mapgeo

import "testing"

func TestZoneOf(t *testing.T) {
	cases := []struct {
		x, y float64
		want string
	}{
		{9866, 4414, ZoneDragonPit},
		{5007, 10471, ZoneBaronPit},
		{1000, 1000, ZoneBlueBase},
		{14000, 14000, ZoneRedBase},
		{1000, 9000, ZoneTopLane},
		{9000, 1000, ZoneBotLane},
		{7500, 7500, ZoneMidLane},
		{6200, 8700, ZoneRiver},
		{3500, 7500, ZoneBlueTopJg},
		{11500, 7500, ZoneRedBotJg},
	}
	for _, c := range cases {
		if got := ZoneOf(c.x, c.y); got != c.want {
			t.Errorf("ZoneOf(%v,%v) = %s, want %s", c.x, c.y, got, c.want)
		}
	}
}
