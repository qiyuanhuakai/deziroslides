//go:build !js && !wasip1

package luahost

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"runtime/debug"
	"time"
)

const workerFlag = "--dzs-internal-lua-v1"

type reply struct {
	Result Result `json:"result"`
	Fault  *Fault `json:"error,omitempty"`
}

// ServeWorker handles the inherited authoring or playback pipes. Standalone
// hosts using Process should call this at the start of main and return when
// it reports true. A script can never select a command or a local path.
func ServeWorker() bool {
	if len(os.Args) != 2 || os.Args[1] != workerFlag && os.Args[1] != serviceFlag {
		return false
	}
	debug.SetMemoryLimit(96 << 20)
	if os.Args[1] == serviceFlag {
		serveReactions()
		return true
	}
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, MaxWire+1))
	if err != nil {
		raw = nil
	}
	_, _ = os.Stdout.Write(answer(raw, false))
	return true
}
func answer(raw []byte, playback bool) []byte {
	var q Request
	var err error
	r := reply{}
	if len(raw) > MaxWire || !json.Valid(raw) || json.Unmarshal(raw, &q) != nil || playback && !playbackRequest(q) {
		r.Fault = fault("invalid_input", "invalid worker request")
	} else {
		r.Result, err = Run(context.Background(), q)
		if err != nil {
			r.Fault = classify(err, "runtime_error")
		}
	}
	msg, e := json.Marshal(r)
	if e != nil || len(msg) > MaxWire {
		msg = []byte(`{"error":{"code":"budget_exceeded","message":"worker output limit"}}`)
	}
	return msg
}

// Process runs the same interpreter in an expendable copy of this binary.
// It waits for the child's exit on every path, including cancellation.
// The process boundary supplies the hard wall-clock cutoff; the VM still
// enforces its own smaller instruction, depth, memory and callback budgets.
func Process(ctx context.Context, q Request) (Result, error) {
	if err := q.validate(); err != nil {
		return Result{}, err
	}
	if ctx.Err() != nil {
		return Result{}, classify(ctx.Err(), "cancelled")
	}
	l := q.Limits.Effective()
	raw, err := json.Marshal(q)
	if err != nil || len(raw) > MaxWire {
		return Result{}, fault("invalid_input", "invalid worker input")
	}
	self, err := os.Executable()
	if err != nil {
		return Result{}, fault("execution_disabled", "no worker executable")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(l.TimeoutMS)*time.Millisecond+800*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, self, workerFlag)
	cmd.Stdin = bytes.NewReader(raw)
	cmd.Env = []string{"GOMAXPROCS=1", "GOMEMLIMIT=96MiB", "GOTRACEBACK=none"}
	hideWindow(cmd)
	var buffer bytes.Buffer
	cmd.Stdout = &buffer
	err = cmd.Run()
	if ctx.Err() != nil {
		return Result{}, classify(ctx.Err(), "cancelled")
	}
	var r reply
	if err != nil || buffer.Len() == 0 || buffer.Len() > MaxWire || json.Unmarshal(buffer.Bytes(), &r) != nil {
		return Result{}, fault("execution_failed", "isolated Lua worker stopped")
	}
	if r.Fault != nil {
		return Result{}, r.Fault
	}
	return r.Result, nil
}
