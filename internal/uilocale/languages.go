// Package uilocale shares the supported interface language registry with the frontend.
package uilocale

import (
	_ "embed"
	"encoding/json"
)

//go:embed languages.json
var data []byte
var Names = func() map[string]string {
	var names map[string]string
	if err := json.Unmarshal(data, &names); err != nil {
		panic(err)
	}
	return names
}()

func Valid(code string) bool { _, ok := Names[code]; return ok }
