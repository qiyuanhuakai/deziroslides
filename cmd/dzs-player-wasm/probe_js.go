//go:build js && wasm && dzs_interactive

package main

import "github.com/qiyuanhuakai/deziroslides/luaplay"

// Only experimental builds exercise the combined runtime inside a disposable
// worker. Production keeps the rendering module independent of the evaluator.
func registerProbe() { luaplay.Register() }
