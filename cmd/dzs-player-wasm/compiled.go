//go:build js && wasm && dzs_compiled

package main

// An exported presentation already contains its checked audience plan.
// Leave the authoring format decoder out of its offline payload.
const allowOpen = false
