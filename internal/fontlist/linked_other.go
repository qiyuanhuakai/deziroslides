//go:build !windows && !wasm

package fontlist

func linkedFonts() []string { return nil }
