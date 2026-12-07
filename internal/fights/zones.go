package fights

import "math"

// Summoner's Rift schematic geometry in GRID map units. Blue base is the
// bottom-left corner, red base the top-right. The river runs along x+y ≈ MapSize.
const (
	MapSize = 14870.0
)

var (
	DragonPit = [2]float64{9866, 4414}
	BaronPit  = [2]float64{5007, 10471}
)

// Zone names, in the order the UI lists them.
var Zones = []string{
	"dragon_pit", "baron_pit", "top_river", "bot_river",
	"blue_jungle_top", "blue_jungle_bot", "red_jungle_top", "red_jungle_bot",
	"top_lane", "mid_lane", "bot_lane", "blue_base", "red_base",
}

// ZoneLabel is the human label for a zone.
var ZoneLabel = map[string]string{
	"dragon_pit": "Dragon pit", "baron_pit": "Baron pit",
	"top_river": "Top river", "bot_river": "Bot river",
	"blue_jungle_top": "Blue jungle (top)", "blue_jungle_bot": "Blue jungle (bot)",
	"red_jungle_top": "Red jungle (top)", "red_jungle_bot": "Red jungle (bot)",
	"top_lane": "Top lane", "mid_lane": "Mid lane", "bot_lane": "Bot lane",
	"blue_base": "Blue base", "red_base": "Red base",
}

func dist(ax, ay, bx, by float64) float64 { return math.Hypot(ax-bx, ay-by) }

// Zone classifies a map position. These are our own schematic polygons, not
// Riot map art.
func Zone(x, y float64) string {
	switch {
	case dist(x, y, DragonPit[0], DragonPit[1]) < 1500:
		return "dragon_pit"
	case dist(x, y, BaronPit[0], BaronPit[1]) < 1500:
		return "baron_pit"
	case x < 4800 && y < 4800 && x+y < 7600:
		return "blue_base"
	case x > MapSize-4800 && y > MapSize-4800 && x+y > 2*MapSize-7600:
		return "red_base"
	case x < 2300 || y > MapSize-2300:
		return "top_lane"
	case y < 2300 || x > MapSize-2300:
		return "bot_lane"
	case math.Abs(x-y) < 1400:
		return "mid_lane"
	}
	river := x + y - MapSize
	top := y > x
	switch {
	case math.Abs(river) < 1300 && top:
		return "top_river"
	case math.Abs(river) < 1300:
		return "bot_river"
	case river < 0 && top:
		return "blue_jungle_top"
	case river < 0:
		return "blue_jungle_bot"
	case top:
		return "red_jungle_top"
	default:
		return "red_jungle_bot"
	}
}

// Half reports which team's half of the map a point is on.
func Half(x, y float64) string {
	if x+y < MapSize {
		return "blue"
	}
	return "red"
}
