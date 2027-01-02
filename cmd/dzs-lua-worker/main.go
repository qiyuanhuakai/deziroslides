//go:build js && wasm

// Command dzs-lua-worker is the optional, isolated reactive evaluator.
package main

import "github.com/qiyuanhuakai/deziroslides/luaplay"

func main() {
	luaplay.Register()
	select {}
}
