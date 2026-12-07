// Package grid reads GRID League of Legends series feeds (.jsonl.zst) and
// replays them into per-game state, emitting normalized records.
package grid

import (
	"encoding/json"
	"time"
)

// Envelope is one line of a GRID feed.
type Envelope struct {
	ID             string    `json:"id"`
	OccurredAt     time.Time `json:"occurredAt"`
	SeriesID       string    `json:"seriesId"`
	SequenceNumber int       `json:"sequenceNumber"`
	Events         []Event   `json:"events"`
}

// Event is one GRID event. Only the fields used by the replay are decoded.
type Event struct {
	ID                string       `json:"id"`
	Type              string       `json:"type"`
	Actor             Ref          `json:"actor"`
	Action            string       `json:"action"`
	Target            Ref          `json:"target"`
	SeriesState       *SeriesState `json:"seriesState"`
	SeriesStateDelta  *SeriesState `json:"seriesStateDelta"`
	IncludesFullState bool         `json:"includesFullState"`
}

// Ref is the actor or target of an event.
type Ref struct {
	Type       string          `json:"type"`
	ID         string          `json:"id"`
	StateDelta json.RawMessage `json:"stateDelta"`
}

// SeriesState is a (possibly partial) series state.
type SeriesState struct {
	ID       string      `json:"id"`
	Valid    *bool       `json:"valid"`
	Finished *bool       `json:"finished"`
	Games    []GameState `json:"games"`
}

type Clock struct {
	CurrentSeconds *float64 `json:"currentSeconds"`
	Ticking        *bool    `json:"ticking"`
}

type GameState struct {
	ID                  string        `json:"id"`
	SequenceNumber      *int          `json:"sequenceNumber"`
	Started             *bool         `json:"started"`
	Finished            *bool         `json:"finished"`
	StartedAt           *time.Time    `json:"startedAt"`
	Clock               *Clock        `json:"clock"`
	Teams               []TeamState   `json:"teams"`
	NonPlayerCharacters []NPCState    `json:"nonPlayerCharacters"`
	Structures          []StructState `json:"structures"`
	DraftActions        []DraftAction `json:"draftActions"`
}

type TeamState struct {
	ID      string        `json:"id"`
	Name    *string       `json:"name"`
	Side    *string       `json:"side"`
	Won     *bool         `json:"won"`
	Players []PlayerState `json:"players"`
}

type Pos struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type Character struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Ability struct {
	ID    string `json:"id"`
	Ready *bool  `json:"ready"`
}

type ObjectiveState struct {
	ID              string `json:"id"`
	Type            string `json:"type"`
	CompletionCount *int   `json:"completionCount"`
}

type PlayerState struct {
	ID               string           `json:"id"`
	Name             *string          `json:"name"`
	Character        *Character       `json:"character"`
	NetWorth         *float64         `json:"netWorth"`
	Position         *Pos             `json:"position"`
	Alive            *bool            `json:"alive"`
	CurrentHealth    *float64         `json:"currentHealth"`
	MaxHealth        *float64         `json:"maxHealth"`
	ExperiencePoints *float64         `json:"experiencePoints"`
	Abilities        []Ability        `json:"abilities"`
	Objectives       []ObjectiveState `json:"objectives"`
	KillAssistsGiven *int             `json:"killAssistsGiven"`
}

type NPCState struct {
	ID       string  `json:"id"`
	Type     *string `json:"type"`
	Side     *string `json:"side"`
	Alive    *bool   `json:"alive"`
	Position *Pos    `json:"position"`
}

type StructState struct {
	ID        string  `json:"id"`
	Type      *string `json:"type"`
	Side      *string `json:"side"`
	TeamID    *string `json:"teamId"`
	Destroyed *bool   `json:"destroyed"`
	Position  *Pos    `json:"position"`
}

type DraftAction struct {
	ID             string `json:"id"`
	SequenceNumber int    `json:"sequenceNumber"`
	Type           string `json:"type"`
	Drafter        struct {
		ID string `json:"id"`
	} `json:"drafter"`
	Draftable struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"draftable"`
}
