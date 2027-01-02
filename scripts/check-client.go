//go:build ignore

// Run from the repository root with go run scripts/check-client.go.
// A file proxy and cold module cache exercise distribution without publishing
// a tag or adding a private replace. No machine-installed DZS files are used.
package main

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"golang.org/x/mod/module"
	modzip "golang.org/x/mod/zip"
)

const name = "github.com/qiyuanhuakai/deziroslides"
const version = "v0.5.0"

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func write(p string, b []byte) {
	must(os.MkdirAll(filepath.Dir(p), 0755))
	must(os.WriteFile(p, b, 0644))
}
func read(p string) []byte { b, err := os.ReadFile(p); must(err); return b }
func proxyURL(dir string) string {
	p := filepath.ToSlash(dir)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	tmp, err := os.MkdirTemp("", "dzs-client-*")
	must(err)
	defer os.RemoveAll(tmp)
	root := filepath.Join(tmp, "source")
	for _, p := range []string{"go.mod", "go.sum", "LICENSE"} {
		write(filepath.Join(root, p), read(p))
	}
	for _, p := range []string{"core", "internal/archivecheck", "dzsp", "luaext", "luahost", "luaplay"} {
		must(filepath.WalkDir(p, func(file string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if d.Type().IsRegular() && strings.HasSuffix(file, ".go") && !strings.HasSuffix(file, "_test.go") {
				write(filepath.Join(root, file), read(file))
			}
			return nil
		}))
	}
	proxy := filepath.Join(tmp, "proxy")
	base := filepath.Join(proxy, name, "@v", version)
	write(base+".info", []byte("{\"Version\":\""+version+"\",\"Time\":\"2026-01-01T00:00:00Z\"}"))
	write(base+".mod", read("go.mod"))
	f, err := os.Create(base + ".zip")
	must(err)
	must(modzip.CreateFromDir(f, module.Version{Path: name, Version: version}, root))
	must(f.Close())
	cache, err := exec.CommandContext(ctx, "go", "env", "GOMODCACHE").Output()
	must(err)
	hostProxy := proxyURL(filepath.Join(strings.TrimSpace(string(cache)), "cache", "download"))
	exes := filepath.Join(tmp, "bin")
	client := filepath.Join(tmp, "client")
	must(os.CopyFS(client, os.DirFS("examples/go-client")))
	fixture, err := dzsp.PackFS(ctx, os.DirFS("examples/extensions/leaf"))
	must(err)
	pack := filepath.Join(client, "memory/assets/leaves.dzsp")
	write(pack, fixture)
	write(filepath.Join(client, "input.json"), read("examples/extensions/leaf-input.json"))
	env := append(os.Environ(), "GOWORK=off", "GOFLAGS=", "CGO_ENABLED=0", "GOTOOLCHAIN=local", "GONOPROXY=none", "GONOSUMDB="+name, "GOPROXY="+proxyURL(proxy)+","+hostProxy, "GOMODCACHE="+filepath.Join(tmp, "modules"))
	run := func(dir, exe string, stdin []byte, args ...string) []byte {
		cmd := exec.CommandContext(ctx, exe, args...)
		cmd.Dir = dir
		cmd.Env = env
		cmd.Stdin = bytes.NewReader(stdin)
		cmd.Stderr = os.Stderr
		out, err := cmd.Output()
		must(err)
		return out
	}
	must(os.MkdirAll(exes, 0755))
	run(client, "go", nil, "build", "-mod=mod", "-trimpath", "-o", exes+string(os.PathSeparator), "./...")
	bin := func(id string) string {
		if runtime.GOOS == "windows" {
			id += ".exe"
		}
		return filepath.Join(exes, id)
	}
	for _, p := range []string{"replay", "static", "memory", "generate"} {
		raw := run(client, "go", nil, "list", "-mod=readonly", "-deps", "./"+p)
		paths := strings.Fields(string(raw))
		for _, dep := range paths {
			if strings.Contains(dep, "/mygo") || strings.Contains(dep, "mcp-go") || strings.Contains(dep, "/luaauthor") || strings.Contains(dep, "/internal/store") || strings.Contains(dep, "/internal/dzs") || strings.Contains(dep, "/internal/ui") || strings.Contains(dep, "/pkgmanager") || p != "generate" && (strings.HasPrefix(dep, "github.com/yuchanns/moelua") || dep == name+"/luahost") || p != "memory" && p != "generate" && (dep == "archive/zip" || dep == name+"/dzsp") {
				panic(p + " imports " + dep)
			}
		}
		if slices.Contains(paths, "github.com/yuchanns/moelua") != (p == "generate") {
			panic("unexpected Lua dependency")
		}
		stat, err := os.Stat(bin(p))
		must(err)
		fmt.Printf("%s imports=%d bytes=%d\n", p, len(paths), stat.Size())
	}
	if bytes.Contains(read(filepath.Join(client, "go.mod")), []byte("replace")) {
		panic("replace in external module")
	}
	a := run(client, bin("memory"), nil, pack)
	b := run(client, bin("memory"), nil)
	if !bytes.Equal(a, b) {
		panic("embedded fixture differs")
	}
	c := run(client, bin("generate"), nil, "--approve-leaf-reveal", pack, "input.json")
	d := run(client, bin("static"), nil)
	sample, err := dzsp.PackFS(ctx, os.DirFS("examples/extensions/alignment"))
	must(err)
	lecture := filepath.Join(client, "alignment.dzsp")
	write(lecture, sample)
	write(filepath.Join(client, "records.json"), read("examples/extensions/alignment-input.json"))
	recorded := run(client, bin("generate"), nil, "--approve-alignment", lecture, "records.json")
	if cli := os.Getenv("DZS_TEST_CLI"); cli != "" {
		cmd, err := filepath.Abs(cli)
		must(err)
		env = append(env, "DZS_PACKAGE_DIR="+filepath.Join(tmp, "profile"))
		run(client, cmd, nil, "package", "install", lecture, "--json")
		run(client, cmd, nil, "package", "build", "org.deziro.bioinformatics/alignment", "--input", "records.json", "--out", "recorded.json", "--allow-generator", "--json")
		if !bytes.Equal(recorded, read(filepath.Join(client, "recorded.json"))) {
			panic("external generator and DZS disagree")
		}
		run(client, cmd, nil, "package", "remove", "org.deziro.bioinformatics", "--json")
		fmt.Println("same package + input produce identical scene bytes")
	}
	must(os.Remove(lecture))
	must(os.Remove(pack))
	empty := filepath.Join(tmp, "replay")
	must(os.Mkdir(empty, 0755))
	for _, tc := range []struct {
		label  string
		src    []byte
		expect string
	}{
		{"memory", a, "0=[] 1=[A] 3=[A,B,C] 1=[A] 0=[]"},
		{"generator", c, "0=[] 1=[A,B] 2=[A,B,C] 1=[A,B] 0=[]"},
		{"alignment", recorded, "0=pending/0 1=pending/0 12=5/5 1=pending/0 0=pending/0"},
		{"static", d, "0=[] 1=[Hi] 1=[Hi] 1=[Hi] 0=[]"},
	} {
		result := strings.Join(strings.Fields(string(run(empty, bin("replay"), tc.src))), " ")
		if result != tc.expect {
			panic(tc.label + ": " + result)
		}
		fmt.Println(tc.label, result)
	}
}
