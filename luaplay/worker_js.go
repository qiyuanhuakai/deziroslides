//go:build js && wasm

// The worker contains the event adapter only. It cannot open packages, load
// documents, issue editor commands or access the audience host's functions.
package luaplay

import (
	"context"
	"encoding/json"
	"syscall/js"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
	"github.com/qiyuanhuakai/deziroslides/luahost"
)

func call(_ js.Value, args []js.Value) (out any) {
	const invalid = `{"failure":"invalid_input"}`
	defer func() {
		if recover() != nil {
			out = `{"failure":"execution_failed"}`
		}
	}()
	if len(args) != 1 || args[0].Type() != js.TypeString {
		return invalid
	}
	var job reaction.Job
	if contract.Decode([]byte(args[0].String()), &job, reaction.MaxBytes+reaction.MaxState+4096) != nil {
		return invalid
	}
	result, metrics := Run(context.Background(), job, luahost.Run)
	raw, err := json.Marshal(struct {
		reaction.Answer
		Metrics luahost.Metrics `json:"metrics"`
	}{result, metrics})
	if err != nil {
		return invalid
	}
	return string(raw)
}

// Register exposes just the bounded job protocol to the hosting Worker.
func Register() { js.Global().Set("__dzsWorker", js.FuncOf(call)) }
