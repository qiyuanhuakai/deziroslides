// Package integration tests the installed interface over real stdio.
// It never imports the editor, Lua packages or the MCP implementation.
package integration

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type obj = map[string]any

func get(v any, path ...any) any {
	for _, k := range path {
		switch x := k.(type) {
		case string:
			r, _ := v.(obj)
			v = r[x]
		case int:
			a, _ := v.([]any)
			if x < 0 || x >= len(a) {
				return nil
			}
			v = a[x]
		}
	}
	return v
}
func number(v any) float64 { x, _ := v.(float64); return x }
func list(v any) []any     { x, _ := v.([]any); return x }
func update(o obj, more obj) obj {
	c := maps.Clone(o)
	if c == nil {
		c = obj{}
	}
	maps.Copy(c, more)
	return c
}
func raw(v any) string { b, _ := json.Marshal(v); return string(b) }
func check(t *testing.T, condition bool, msg ...any) {
	t.Helper()
	if !condition {
		t.Fatal(msg...)
	}
}
func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func parse(t *testing.T, b []byte) obj {
	t.Helper()
	var out obj
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("%v %.280s", err, b)
	}
	return out
}

type session struct {
	t        *testing.T
	out, cli string
	cmd      *exec.Cmd
	input    io.WriteCloser
	sink     *json.Encoder
	reader   *bufio.Reader
	id       int
}

func bin(t *testing.T) string {
	t.Helper()
	path := os.Getenv("DZS_TEST_CLI")
	if path == "" {
		t.Skip("set DZS_TEST_CLI to an absolute path to a built dzs executable")
	}
	check(t, filepath.IsAbs(path), "absolute DZS_TEST_CLI required")
	return path
}
func fixture(name string) string {
	p, _ := filepath.Abs(filepath.Join("../..", name))
	return p
}
func start(t *testing.T, project string, args ...string) *session {
	t.Helper()
	return startAt(t, t.TempDir(), project, args...)
}
func startAt(t *testing.T, home, project string, args ...string) *session {
	t.Helper()
	file := bin(t)
	out := t.TempDir()
	flags := []string{"mcp", "--output-dir", out}
	if os.Getenv("DZS_TEST_GUI") == "1" {
		flags = append(flags, "--gui")
	}
	if project != "" {
		in := fixture(project)
		if filepath.IsAbs(project) {
			in = project
		}
		copy := filepath.Join(out, "in"+filepath.Base(in))
		if err := os.WriteFile(copy, readFile(t, in), 0600); err != nil {
			t.Fatal(err)
		}
		flags = append(flags, copy)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	// Closing stdin lets the server flush outstanding receipts before cleanup.
	defer func() {
		if t.Failed() {
			cancel()
		}
	}()
	cmd := exec.CommandContext(ctx, file, append(flags, args...)...)
	cmd.Stderr = os.Stderr
	cmd.Dir = out
	cmd.Env = append(os.Environ(), "SLIDES_ISOLATED=1", "MYGO_AUTOMATION="+filepath.Join(out, "test.sock"), "DZS_PACKAGE_DIR="+filepath.Join(out, "packages"), "XDG_CACHE_HOME="+home, "XDG_CONFIG_HOME="+home, "LOCALAPPDATA="+home, "APPDATA="+home)
	input, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	s := &session{t: t, cli: file, out: out, cmd: cmd, input: input, sink: json.NewEncoder(input), reader: bufio.NewReader(stdout)}
	t.Cleanup(func() {
		_ = input.Close()
		timer := time.AfterFunc(4*time.Second, cancel)
		_ = cmd.Wait()
		timer.Stop()
		cancel()
	})
	s.rpc("initialize", obj{"protocolVersion": "2025-06-18", "clientInfo": obj{"name": "dzs-stdio-test", "version": "1"}, "capabilities": obj{}})
	s.rpc("notifications/initialized", obj{})
	tools := s.rpc("tools/list", obj{})
	for _, name := range []string{"get_capabilities", "preview_lua", "inspect_visuals", "apply_changes", "save_as", "history", "get_motion_catalog"} {
		check(t, strings.Contains(raw(tools), `"name":"`+name+`"`), "tool missing", name)
	}
	return s
}
func (s *session) rpc(method string, params obj) obj {
	s.t.Helper()
	s.id++
	msg := obj{"jsonrpc": "2.0", "method": method, "params": params}
	notice := strings.HasPrefix(method, "notifications/")
	if !notice {
		msg["id"] = s.id
	}
	if err := s.sink.Encode(msg); err != nil {
		s.t.Fatal(err)
	}
	if notice {
		return nil
	}
	for {
		b, err := s.reader.ReadBytes('\n')
		if err != nil {
			s.t.Fatal(method, err)
		}
		got := parse(s.t, b)
		if got["id"] != float64(s.id) {
			continue
		}
		if got["error"] != nil {
			s.t.Fatal(method, got["error"])
		}
		return got["result"].(obj)
	}
}
func (s *session) request(name string, a obj, reject string) obj {
	s.t.Helper()
	if a == nil {
		a = obj{}
	}
	res := s.rpc("tools/call", obj{"name": name, "arguments": a})
	text, _ := get(res, "content", 0, "text").(string)
	if (res["isError"] == true) != (reject != "") || reject != "" && !strings.Contains(text, reject) {
		s.t.Fatalf("%s expected %q: %.512s", name, reject, text)
	}
	return parse(s.t, []byte(text))
}
func (s *session) call(name string, args ...obj) obj {
	s.t.Helper()
	var a obj
	if len(args) > 0 {
		a = args[0]
	}
	return s.request(name, a, "")
}
func (s *session) frame(a obj) obj {
	s.t.Helper()
	r := s.call("wait_for_render_settle", update(obj{"step_index": 0, "timeout_ms": 15000}, a))
	same(s.t, r["capture_source"], "mygo.offscreen")
	s.release(r)
	return r
}
func (s *session) release(r obj) {
	s.t.Helper()
	path := fmt.Sprint(r["capture_target"])
	b := readFile(s.t, path)
	info, err := png.DecodeConfig(bytes.NewReader(b))
	check(s.t, err == nil && len(b) > 700 && info.Width > 0 && info.Height > 0 && (r["capture_source"] == "mygo.offscreen" || r["capture_source"] == "chromium.headless"), "invalid isolated image", err)
	if r["width"] != nil {
		check(s.t, int(number(r["width"])) == info.Width, "width mismatch")
	}
	s.call("release_preview", obj{"preview_id": r["preview_id"]})
	_, err = os.Stat(path)
	check(s.t, errors.Is(err, os.ErrNotExist), "preview not released")
}
func (s *session) run(stdin string, fail bool, args ...string) []byte {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(s.t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.cli, args...)
	cmd.Stdin = strings.NewReader(stdin)
	stdout, stderr := new(bytes.Buffer), new(bytes.Buffer)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()
	if (err != nil) != fail || ctx.Err() != nil {
		s.t.Fatalf("%v %v: %.260s %.260s", args, err, stdout.String(), stderr.String())
	}
	if stdout.Len() == 0 {
		return stderr.Bytes()
	}
	return stdout.Bytes()
}
func same(t *testing.T, a, b any) {
	t.Helper()
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("mismatch %.360s vs %.360s", raw(a), raw(b))
	}
}
