package main

import (
	"bytes"
	"context"
	"embed"
	"log"
	"os"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
)

//go:embed assets
var files embed.FS

func build(ctx context.Context, raw []byte, input core.Object) (core.Snapshot, error) {
	engine := core.New()
	defer engine.Close()
	pkg, err := dzsp.Open(bytes.NewReader(raw), int64(len(raw)), dzsp.DataOnly())
	if err != nil {
		return core.Snapshot{}, err
	}
	defer pkg.Close()
	mount, err := dzsp.Mount(ctx, engine, pkg, dzsp.Options{})
	if err != nil {
		return core.Snapshot{}, err
	}
	defer mount.Close()
	ref := "org.deziro.leaves/list"
	desc, err := engine.Describe(ref)
	if err != nil {
		return core.Snapshot{}, err
	}
	if err := desc.Validate(input); err != nil {
		return core.Snapshot{}, err
	}
	scene, err := engine.Build(ctx, ref, input)
	if err != nil {
		return core.Snapshot{}, err
	}
	defer scene.Close()
	return scene.Bake(ctx, core.Portable)
}
func main() {
	var raw []byte
	var err error
	if len(os.Args) == 2 {
		raw, err = os.ReadFile(os.Args[1])
	} else {
		raw, err = files.ReadFile("assets/leaves.dzsp")
	}
	if err != nil {
		log.Fatal(err)
	}
	labels := []any{}
	for _, v := range []string{"A", "B", "C"} {
		labels = append(labels, core.Object{"id": v, "label": v})
	}
	out, err := build(context.Background(), raw, core.Object{"leaves": labels, "gap": 32})
	if err != nil {
		log.Fatal(err)
	}
	data, err := out.Bytes()
	if err != nil {
		log.Fatal(err)
	}
	if _, err = os.Stdout.Write(data); err != nil {
		log.Fatal(err)
	}
}
