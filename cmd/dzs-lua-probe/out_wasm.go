//go:build js && wasm

package main

import "syscall/js"

func publish(s string) { js.Global().Set("__dzsProbe", s) }
