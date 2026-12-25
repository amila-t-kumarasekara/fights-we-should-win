// Package mapgeo assigns Summoner's Rift positions to coarse zones. The
// zones are our own schematic regions (no Riot map art), in game units:
// blue base is near (0,0), red base near (15000,15000).
package mapgeo

import "math"

const (
	ZoneDragonPit = "dragon_pit"
	ZoneBaronPit  = "baron_pit"
	ZoneRiver     = "river"
	ZoneBlueBase  = "blue_base"
	ZoneRedBase   = "red_base"
	ZoneTopLane   = "top_lane"
	ZoneMidLane   = "mid_lane"
	ZoneBotLane   = "bot_lane"
	ZoneBlueTopJg = "blue_top_jungle"
	ZoneBlueBotJg = "blue_bot_jungle"
	ZoneRedTopJg  = "red_top_jungle"
	ZoneRedBotJg  = "red_bot_jungle"
)

var DragonPit = [2]float64{9866, 4414}
var BaronPit = [2]float64{5007, 10471}

// Zones lists every zone in display order.
var Zones = []string{
	ZoneBaronPit, ZoneDragonPit, ZoneRiver, ZoneTopLane, ZoneMidLane, ZoneBotLane,
	ZoneBlueTopJg, ZoneBlueBotJg, ZoneRedTopJg, ZoneRedBotJg, ZoneBlueBase, ZoneRedBase,
}

// Group maps a zone to a coarse group used as a model feature.
func Group(z string) string {
	switch z {
	case ZoneDragonPit, ZoneBaronPit:
		return "pit"
	case ZoneRiver:
		return "river"
	case ZoneTopLane, ZoneMidLane, ZoneBotLane:
		return "lane"
	case ZoneBlueBase, ZoneRedBase:
		return "base"
	}
	return "jungle"
}

func Dist(ax, ay, bx, by float64) float64 { return math.Hypot(ax-bx, ay-by) }

// ZoneOf classifies a point.
func ZoneOf(x, y float64) string {
	if Dist(x, y, DragonPit[0], DragonPit[1]) < 1300 {
		return ZoneDragonPit
	}
	if Dist(x, y, BaronPit[0], BaronPit[1]) < 1300 {
		return ZoneBaronPit
	}
	if x < 4600 && y < 4600 && x+y < 7600 {
		return ZoneBlueBase
	}
	if x > 10200 && y > 10200 && x+y > 22200 {
		return ZoneRedBase
	}
	// Lanes: top hugs the left and top edges, bot the bottom and right edges,
	// mid follows the y = x diagonal.
	if x < 2100 || y > 12900 {
		return ZoneTopLane
	}
	if y < 2100 || x > 12900 {
		return ZoneBotLane
	}
	if math.Abs(x-y) < 1300 {
		return ZoneMidLane
	}
	// River runs along x + y = 14800 between the lanes.
	if math.Abs(x+y-14800) < 1400 {
		return ZoneRiver
	}
	blueSide := x+y < 14800
	topSide := y > x
	switch {
	case blueSide && topSide:
		return ZoneBlueTopJg
	case blueSide:
		return ZoneBlueBotJg
	case topSide:
		return ZoneRedTopJg
	default:
		return ZoneRedBotJg
	}
}
