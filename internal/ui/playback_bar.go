package ui

import (
	_ "embed"
	"encoding/json"
)

//go:generate go test -tags mygo_nowebview -run ^TestStandalonePlayerThemes$ -args -update-player-themes

// Both the MyGo and offline players read the order, breakpoints and SVG
// paths from this file. The host keeps ownership of its actual commands.
//
//go:embed playback-bar.json
var playbackBarJSON []byte

type playbackBar struct {
	HideAfterMS int                `json:"hideAfterMs"`
	EdgeHeight  float32            `json:"edgeHeight"`
	Navigation  []string           `json:"navigation"`
	Ink         []string           `json:"ink"`
	Window      []string           `json:"window"`
	MinWidth    map[string]float32 `json:"minWidth"`
	Icons       map[string]string  `json:"icons"`
}

var PlaybackBar = func() playbackBar {
	var layout playbackBar
	if err := json.Unmarshal(playbackBarJSON, &layout); err != nil {
		panic(err)
	}
	return layout
}()
