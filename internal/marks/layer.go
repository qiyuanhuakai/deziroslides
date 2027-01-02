// Package marks is the shared column projection for native, WASM and
// selection hit-testing. Authored overrides and manual edits are separate.
package marks

import (
	"encoding/json"

	"github.com/qiyuanhuakai/deziroslides/core/batch"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
)

type O = contract.Object

func Decode(config O) (batch.Layer, error) {
	var l batch.Layer
	b, err := json.Marshal(config["marks"])
	if err != nil || len(b) > batch.MaxBytes {
		return l, contract.Error("invalid_input", "marks", "invalid or oversized layer")
	}
	if err = json.Unmarshal(b, &l); err != nil {
		return batch.Layer{}, contract.Error("invalid_input", "marks", err.Error())
	}
	if config["manual"] != nil {
		var edits []batch.Delta
		b, err = json.Marshal(config["manual"])
		if err != nil || len(b) > batch.MaxBytes {
			return l, contract.Error("invalid_input", "manual", "invalid mark overrides")
		}
		if err = json.Unmarshal(b, &edits); err != nil {
			return l, err
		}
		for _, d := range edits {
			if d.Origin != "manual" {
				return l, contract.Error("invalid_input", "manual", "manual overrides required")
			}
		}
		l.Edits = append(l.Edits, edits...)
	}
	return l, l.Validate()
}
