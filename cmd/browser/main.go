//go:build js && wasm

package main

import (
	"encoding/json"
	"fws/internal/query"
	"syscall/js"
)

func scout(_ js.Value, args []js.Value) any {
	var rows []query.PracticeGame
	var filter query.ScoutFilter
	if len(args) != 2 || json.Unmarshal([]byte(args[0].String()), &rows) != nil || json.Unmarshal([]byte(args[1].String()), &filter) != nil {
		return nil
	}
	r, err := query.PracticeScout(rows, filter)
	if err != nil {
		return nil
	}
	b, err := json.Marshal(r)
	if err != nil {
		return nil
	}
	return string(b)
}
func main() {
	js.Global().Set("practiceScout", js.FuncOf(scout))
	select {}
}
