//go:build js && wasm && dzs_compiled

package store

// The exported HTML runtime accepts only a compiled public plan via
// webplayer.Decode. Reject any attempt to compile source in this build.
// A direct file opener always uses the full validators from schema.go.
func Validate(O) error                      { return issue("COMPILED_PLAN_ONLY", "") }
func validateProjection(d O, _ *Plan) error { return Validate(d) }
