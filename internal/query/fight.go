package query

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

type PlayerRef struct {
	Slot     int    `json:"slot"`
	PlayerID string `json:"player_id"`
	Name     string `json:"name"`
	Champion string `json:"champion"`
	Side     string `json:"side"`
	TeamID   string `json:"team_id"`
}

type KillEvent struct {
	T       float64 `json:"t"`
	Killer  int     `json:"killer"` // slot, -1 for executes
	Victim  int     `json:"victim"`
	Assists []int   `json:"assists"`
	KX      float64 `json:"kx"`
	KY      float64 `json:"ky"`
	VX      float64 `json:"vx"`
	VY      float64 `json:"vy"`
}

type FramePlayer struct {
	Slot     int     `json:"s"`
	X        float32 `json:"x"`
	Y        float32 `json:"y"`
	Alive    bool    `json:"a"`
	HP       float32 `json:"hp"`
	NetWorth float32 `json:"nw"`
	Level    int     `json:"lv"`
	UltReady bool    `json:"u"`
}

type Frame struct {
	T       float64       `json:"t"`
	Players []FramePlayer `json:"p"`
}

type ParticipantRow struct {
	Slot        int     `json:"slot"`
	Kills       int     `json:"kills"`
	Deaths      int     `json:"deaths"`
	Assists     int     `json:"assists"`
	ArrivalT    float64 `json:"arrival_t"`
	NearAtStart bool    `json:"near_at_start"`
	NetWorth    float64 `json:"net_worth"`
}

type ObjectiveRow struct {
	T       float64 `json:"t"`
	Type    string  `json:"type"`
	Subtype string  `json:"subtype"`
	Side    string  `json:"side"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
}

type FightDetail struct {
	NearbyDeaths int                `json:"nearby_deaths"`
	FightRow                        // from the blue side's point of view
	BlueName     string             `json:"blue_name"`
	RedName      string             `json:"red_name"`
	BlueID       string             `json:"blue_id"`
	RedID        string             `json:"red_id"`
	PWinBlue     float64            `json:"p_win_blue"`
	Outcome      string             `json:"outcome"` // blue, red, even
	TagsBlue     []string           `json:"tags_blue"`
	TagsRed      []string           `json:"tags_red"`
	ObjBlue      []string           `json:"obj_blue"`
	ObjRed       []string           `json:"obj_red"`
	Players      []PlayerRef        `json:"players"`
	Kills        []KillEvent        `json:"kills"`
	Participants []ParticipantRow   `json:"participants"`
	Frames       []Frame            `json:"frames"`
	Objectives   []ObjectiveRow     `json:"objectives"`
	Features     map[string]float64 `json:"features"`
	AllReasons   []Reason           `json:"all_reasons"` // blue POV
	GameMinute   float64            `json:"game_minute"`
	Explanation  string             `json:"explanation"`
	TagLabels    map[string]string  `json:"tag_labels"`
}

// GetFight returns everything needed to replay and explain one fight.
func (s *Store) GetFight(ctx context.Context, id string) (*FightDetail, error) {
	row := s.DB.QueryRowContext(ctx, fmt.Sprintf("SELECT %s %s WHERE tf.fight_id = ? AND tf.side = 'blue'", fightCols, fightFrom), id)
	fr, err := scanFight(row, s.labels(), 100)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("fight %q: %w", id, ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	d := &FightDetail{FightRow: fr, BlueName: fr.TeamName, RedName: fr.OppName, BlueID: fr.TeamID, RedID: fr.OppID,
		PWinBlue: round(fr.PWin, 4), AllReasons: fr.Reasons, GameMinute: round(fr.TStart/60, 1)}
	d.FightRow.Reasons = nil
	if len(d.AllReasons) > 8 {
		d.AllReasons = d.AllReasons[:8]
	}

	var tb, tr, ob, or_ string
	if err := s.DB.QueryRowContext(ctx, `SELECT outcome, coalesce(tags_blue,''), coalesce(tags_red,''),
		coalesce(obj_blue,''), coalesce(obj_red,'') FROM fights WHERE fight_id = ?`, id).Scan(&d.Outcome, &tb, &tr, &ob, &or_); err != nil {
		return nil, err
	}
	d.TagsBlue, d.TagsRed, d.ObjBlue, d.ObjRed = splitTags(tb), splitTags(tr), splitTags(ob), splitTags(or_)
	d.TagLabels = map[string]string{}
	for _, t := range append(append([]string{}, d.TagsBlue...), d.TagsRed...) {
		d.TagLabels[t] = TagLabel(t)
	}

	// Players.
	rows, err := s.DB.QueryContext(ctx, `SELECT slot, player_id, player_name, champion, side, team_id
		FROM roster WHERE game_id = ? ORDER BY slot`, fr.GameID)
	if err != nil {
		return nil, err
	}
	slotOf := map[string]int{}
	for rows.Next() {
		var p PlayerRef
		if err := rows.Scan(&p.Slot, &p.PlayerID, &p.Name, &p.Champion, &p.Side, &p.TeamID); err != nil {
			rows.Close()
			return nil, err
		}
		slotOf[p.PlayerID] = p.Slot
		d.Players = append(d.Players, p)
	}
	rows.Close()
	slot := func(id string) int {
		if v, ok := slotOf[id]; ok {
			return v
		}
		return -1
	}

	// Kills.
	rows, err = s.DB.QueryContext(ctx, `SELECT t_s, killer_id, victim_id, assist_ids, killer_x, killer_y, victim_x, victim_y
		FROM kills WHERE fight_id = ? ORDER BY t_s`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k KillEvent
		var killer, victim, assists string
		if err := rows.Scan(&k.T, &killer, &victim, &assists, &k.KX, &k.KY, &k.VX, &k.VY); err != nil {
			rows.Close()
			return nil, err
		}
		k.Killer, k.Victim = slot(killer), slot(victim)
		k.Assists = []int{}
		for _, a := range splitTags(assists) {
			k.Assists = append(k.Assists, slot(a))
		}
		d.Kills = append(d.Kills, k)
	}
	rows.Close()

	// Participants.
	rows, err = s.DB.QueryContext(ctx, `SELECT slot, kills, deaths, assists, arrival_t, near_at_start, net_worth
		FROM fight_participants WHERE fight_id = ? ORDER BY slot`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p ParticipantRow
		if err := rows.Scan(&p.Slot, &p.Kills, &p.Deaths, &p.Assists, &p.ArrivalT, &p.NearAtStart, &p.NetWorth); err != nil {
			rows.Close()
			return nil, err
		}
		d.Participants = append(d.Participants, p)
	}
	rows.Close()

	// Frames.
	rows, err = s.DB.QueryContext(ctx, `SELECT t_s, slot, x, y, alive, hp_pct, net_worth, level, ult_ready
		FROM snapshots WHERE game_id = ? AND t_s BETWEEN ? AND ? ORDER BY t_s, slot`, fr.GameID, fr.TStart-15, fr.TEnd+5)
	if err != nil {
		return nil, err
	}
	var cur *Frame
	for rows.Next() {
		var t float64
		var p FramePlayer
		if err := rows.Scan(&t, &p.Slot, &p.X, &p.Y, &p.Alive, &p.HP, &p.NetWorth, &p.Level, &p.UltReady); err != nil {
			rows.Close()
			return nil, err
		}
		if cur == nil || cur.T != t {
			d.Frames = append(d.Frames, Frame{T: t})
			cur = &d.Frames[len(d.Frames)-1]
		}
		cur.Players = append(cur.Players, p)
	}
	rows.Close()

	// Objectives around the fight.
	rows, err = s.DB.QueryContext(ctx, `SELECT o.t_s, o.type, o.subtype,
		CASE WHEN o.team_id = ? THEN 'blue' WHEN o.team_id = ? THEN 'red' ELSE '' END, o.x, o.y
		FROM objectives o WHERE o.game_id = ? AND o.t_s BETWEEN ? AND ? AND o.type <> 'nexus' ORDER BY o.t_s`,
		d.BlueID, d.RedID, fr.GameID, fr.TStart-15, fr.TEnd+30)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var o ObjectiveRow
		if err := rows.Scan(&o.T, &o.Type, &o.Subtype, &o.Side, &o.X, &o.Y); err != nil {
			rows.Close()
			return nil, err
		}
		d.Objectives = append(d.Objectives, o)
	}
	rows.Close()

	// Raw features.
	d.Features = map[string]float64{}
	frows, err := s.DB.QueryContext(ctx, `SELECT * FROM fight_features WHERE fight_id = ?`, id)
	if err != nil {
		return nil, err
	}
	cols, _ := frows.Columns()
	if frows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := frows.Scan(ptrs...); err != nil {
			frows.Close()
			return nil, err
		}
		for i, c := range cols {
			switch v := vals[i].(type) {
			case float64:
				d.Features[c] = round(v, 3)
			case int32:
				d.Features[c] = float64(v)
			case int64:
				d.Features[c] = float64(v)
			}
		}
	}
	frows.Close()
	d.Explanation = explain(d)
	// A neighboring cluster can be a chase or a separate engagement.
	err = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM kills
      WHERE game_id=? AND fight_id<>? AND t_s BETWEEN ? AND ?
        AND (victim_x-?)^2+(victim_y-?)^2<=4000*4000`, fr.GameID, id, fr.TStart-20, fr.TEnd+20, fr.X, fr.Y).Scan(&d.NearbyDeaths)
	if err != nil {
		return nil, err
	}
	return d, nil
}

// explain writes a one-paragraph, number-backed summary of the fight.
func explain(d *FightDetail) string {
	fav, favP, other := d.BlueName, d.PWinBlue, d.RedName
	if d.PWinBlue < 0.5 {
		fav, favP, other = d.RedName, 1-d.PWinBlue, d.BlueName
	}
	var b strings.Builder
	fmt.Fprintf(&b, "The retrospective win estimate for %s at %s was %.0f%%.", fav, mmss(d.TStart), favP*100)
	var lead []string
	for _, r := range d.AllReasons {
		if len(lead) == 3 {
			break
		}
		dir := r.Contrib
		if d.PWinBlue < 0.5 {
			dir = -dir
		}
		if dir > 0.05 {
			lead = append(lead, strings.ToLower(r.Label))
		}
	}
	if len(lead) > 0 {
		fmt.Fprintf(&b, " Main reasons: %s.", strings.Join(lead, ", "))
	}
	winner := map[string]string{"blue": d.BlueName, "red": d.RedName}[d.Outcome]
	switch {
	case d.Outcome == "even":
		b.WriteString(" The fight ended even.")
	case winner == fav:
		fmt.Fprintf(&b, " %s won it as expected", fav)
	default:
		fmt.Fprintf(&b, " %s won it anyway", other)
	}
	if d.Outcome != "even" {
		fmt.Fprintf(&b, " (kills %d–%d blue–red).", d.KillsFor, d.KillsAgainst)
	}
	loserTags := d.TagsBlue
	if d.Outcome == "blue" {
		loserTags = d.TagsRed
	}
	if d.Outcome != "even" && len(loserTags) > 0 {
		var ls []string
		for _, t := range loserTags {
			ls = append(ls, strings.ToLower(TagLabel(t)))
		}
		fmt.Fprintf(&b, " Review signals: %s.", strings.Join(ls, ", "))
	}
	return b.String()
}

func mmss(t float64) string {
	return fmt.Sprintf("%d:%02d", int(t)/60, int(t)%60)
}
