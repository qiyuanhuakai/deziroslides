//go:build !js && !wasip1

package luahost

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

// A warm process avoids booting the entire desktop binary for each drag.
// There is no persistent script state. Every frame still calls Run with a
// fresh sandbox; only the OS process and Go runtime survive between calls.
const serviceFlag = "--dzs-internal-reaction-v1"

func readMessage(r io.Reader) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(header[:])
	if n == 0 || n > MaxWire {
		return nil, fault("budget_exceeded", "invalid frame size")
	}
	msg := make([]byte, n)
	_, err := io.ReadFull(r, msg)
	return msg, err
}
func sendMessage(w io.Writer, data []byte) error {
	if len(data) == 0 || len(data) > MaxWire {
		return fault("budget_exceeded", "invalid frame size")
	}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(data)))
	if _, err := w.Write(header[:]); err != nil {
		return err
	}
	if n, err := w.Write(data); err != nil {
		return err
	} else if n != len(data) {
		return io.ErrShortWrite
	}
	return nil
}
func serveReactions() {
	for {
		data, err := readMessage(os.Stdin)
		if err != nil {
			return
		}
		if sendMessage(os.Stdout, answer(data, true)) != nil {
			return
		}
	}
}

// Worker is a serial, cancelable adapter for luaplay. Its zero value starts
// no process. Use a dedicated Worker for each independent host lane. Close
// releases the process, including after an interrupted or malformed reply.
type Worker struct {
	mu         sync.Mutex
	process    *exec.Cmd
	stdin      io.WriteCloser
	stdout     io.ReadCloser
	timer      *time.Timer
	generation uint64
	closed     bool
}

func (w *Worker) start() error {
	if w.process != nil {
		return nil
	}
	self, err := os.Executable()
	if err != nil {
		return fault("execution_disabled", "no worker executable")
	}
	cmd := exec.Command(self, serviceFlag)
	hideWindow(cmd)
	cmd.Env = []string{"GOMAXPROCS=1", "GOMEMLIMIT=96MiB", "GOTRACEBACK=none"}
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return err
	}
	w.stdin, w.stdout, w.process = in, out, cmd
	return nil
}

func (w *Worker) stop() {
	w.generation++
	if w.timer != nil {
		w.timer.Stop()
		w.timer = nil
	}
	if w.process == nil {
		return
	}
	w.stdin.Close()
	_ = w.process.Process.Kill()
	w.stdout.Close()
	_ = w.process.Wait()
	w.process, w.stdin, w.stdout = nil, nil, nil
}

func (w *Worker) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	w.stop()
	return nil
}

// Run accepts only a playback-shaped request. The outer process watchdog
// also bounds a blocked pipe or a VM which can no longer check its budget.
func (w *Worker) Run(ctx context.Context, q Request) (Result, error) {
	if err := q.validate(); err != nil {
		return Result{}, err
	}
	if !playbackRequest(q) {
		return Result{}, fault("permission_denied", "expected a playback event")
	}
	data, err := json.Marshal(q)
	if err != nil || len(data) > MaxWire {
		return Result{}, fault("invalid_input", "invalid worker input")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return Result{}, fault("execution_disabled", "worker closed")
	}
	if ctx.Err() != nil {
		return Result{}, classify(ctx.Err(), "cancelled")
	}
	limit := q.Limits.Effective()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(limit.TimeoutMS)*time.Millisecond+800*time.Millisecond)
	defer cancel()
	w.generation++
	if w.timer != nil {
		w.timer.Stop()
		w.timer = nil
	}
	if err := w.start(); err != nil {
		return Result{}, fault("execution_failed", "cannot start playback worker")
	}
	cmd := w.process
	end := context.AfterFunc(ctx, func() { _ = cmd.Process.Kill() })
	var result []byte
	if err = sendMessage(w.stdin, data); err == nil {
		result, err = readMessage(w.stdout)
	}
	if stopped := end(); !stopped || ctx.Err() != nil {
		w.stop()
		return Result{}, classify(ctx.Err(), "cancelled")
	}
	var r reply
	if err != nil || json.Unmarshal(result, &r) != nil {
		w.stop()
		return Result{}, fault("execution_failed", "invalid isolated reply")
	}
	gen := w.generation
	w.timer = time.AfterFunc(20*time.Second, func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		if gen == w.generation {
			w.stop()
		}
	})
	if r.Fault != nil {
		return Result{}, r.Fault
	}
	return r.Result, nil
}
func playbackRequest(q Request) bool {
	return q.Entry != "" && q.Prelude == "" && q.Seed != nil && len(q.Args) == 3
}
