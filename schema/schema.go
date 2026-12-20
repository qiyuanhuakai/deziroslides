// Package schema embeds the original Draft 2020-12 document contract.
package schema

import _ "embed"

//go:embed deziro.schema.json
var Document []byte
