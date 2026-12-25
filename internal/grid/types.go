// Package grid reads GRID League of Legends event feeds (.jsonl.zst) and
// replays them into per-game state. Only the fields the fight engine needs
// are decoded; pointer fields distinguish "absent from a partial state"
// from "present with a zero value".
package grid

import "time"

type Envelope struct {
	ID             string    `json:"id"`
	OccurredAt     time.Time `json:"occurredAt"`
	SeriesID       string    `json:"seriesId"`
	SequenceNumber int       `json:"sequenceNumber"`
	Events         []Event   `json:"events"`
}

type Event struct {
	ID                string       `json:"id"`
	Type              string       `json:"type"`
	Action            string       `json:"action"`
	Actor             Entity       `json:"actor"`
	Target            Entity       `json:"target"`
	SeriesState       *SeriesState `json:"seriesState"`
	SeriesStateDelta  *SeriesState `json:"seriesStateDelta"`
	IncludesFullState bool         `json:"includesFullState"`
}

type Entity struct {
	Type  string       `json:"type"`
	ID    string       `json:"id"`
	State *EntityState `json:"state"`
}

// EntityState covers the parts of actor/target state we read: a player's
// team and position at the moment of the event.
type EntityState struct {
	Name   string           `json:"name"`
	TeamID string           `json:"teamId"`
	Side   string           `json:"side"`
	Game   *EntityGameState `json:"game"`
	// For NPC targets.
	Type     string `json:"type"`
	Position *Pos   `json:"position"`
}

type EntityGameState struct {
	Position *Pos `json:"position"`
}

type Pos struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type SeriesState struct {
	ID       string       `json:"id"`
	Valid    *bool        `json:"valid"`
	Finished *bool        `json:"finished"`
	Teams    []SeriesTeam `json:"teams"`
	Games    []GameState  `json:"games"`
}

type SeriesTeam struct {
	ID      string         `json:"id"`
	Name    *string        `json:"name"`
	Players []SeriesPlayer `json:"players"`
}

type SeriesPlayer struct {
	ID               string `json:"id"`
	KillAssistsGiven *int   `json:"killAssistsGiven"`
}

type GameState struct {
	ID                  string        `json:"id"`
	Started             *bool         `json:"started"`
	Finished            *bool         `json:"finished"`
	StartedAt           *time.Time    `json:"startedAt"`
	Clock               *Clock        `json:"clock"`
	Teams               []GameTeam    `json:"teams"`
	NonPlayerCharacters []NPC         `json:"nonPlayerCharacters"`
	DraftActions        []DraftAction `json:"draftActions"`
	Duration            *string       `json:"duration"`
}

type Clock struct {
	CurrentSeconds *float64 `json:"currentSeconds"`
	Ticking        *bool    `json:"ticking"`
}

type GameTeam struct {
	ID       string        `json:"id"`
	Name     *string       `json:"name"`
	Side     *string       `json:"side"`
	Won      *bool         `json:"won"`
	NetWorth *float64      `json:"netWorth"`
	Players  []PlayerState `json:"players"`
}

type PlayerState struct {
	ID               string      `json:"id"`
	Name             *string     `json:"name"`
	Character        *Ref        `json:"character"`
	Position         *Pos        `json:"position"`
	NetWorth         *float64    `json:"netWorth"`
	Alive            *bool       `json:"alive"`
	CurrentHealth    *float64    `json:"currentHealth"`
	MaxHealth        *float64    `json:"maxHealth"`
	Abilities        []Ability   `json:"abilities"`
	Objectives       []Objective `json:"objectives"`
	KillAssistsGiven *int        `json:"killAssistsGiven"`
}

type Ref struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Ability struct {
	ID    string `json:"id"`
	Ready *bool  `json:"ready"`
}

type Objective struct {
	ID              string `json:"id"`
	Type            string `json:"type"`
	CompletionCount *int   `json:"completionCount"`
}

type NPC struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Alive    *bool  `json:"alive"`
	Position *Pos   `json:"position"`
}

type DraftAction struct {
	SequenceNumber int    `json:"sequenceNumber"`
	Type           string `json:"type"`
	Drafter        Ref    `json:"drafter"`
	Draftable      Ref    `json:"draftable"`
}
