// Package schema embeds the original Draft 2020-12 document contract.
package schema

import _ "embed"

//go:embed deziro.schema.json
var Document []byte

//go:embed deziro-v2.schema.json
var Presentation []byte

//go:embed motion.schema.json
var Motion []byte
