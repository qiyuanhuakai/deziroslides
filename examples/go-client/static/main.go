package main

import (
	"context"
	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"log"
	"os"
)

func main() {
	e := core.New()
	defer e.Close()
	hash := contract.Digest([]byte("hello-v1"))
	d := core.Descriptor{
		Package: core.Identity{ID: "org.example.cards", Version: "1.0.0", SHA256: hash},
		ID:      "hello", Kind: "component", Input: contract.Record(map[string]core.Schema{"text": {Type: "string"}}),
		Output: core.Format, Portability: "portable", Definition: hash, Deterministic: true,
	}
	m, err := e.Register(core.Generator{Desc: d, Generate: func(ctx context.Context, input core.Object) (core.Snapshot, error) {
		return core.Snapshot{
			Initial: core.Initial{Labels: []core.Entity{{ID: "hello", Text: input["text"].(string), Visible: contract.Ptr(false)}}},
			Events:  []core.Event{{ID: "show", Kind: "value.set", Target: core.Target{Entity: "hello", Field: "visible"}, Value: true}},
		}, ctx.Err()
	}})
	if err != nil {
		log.Fatal(err)
	}
	defer m.Close()
	s, err := e.Build(context.Background(), d.Ref(), core.Object{"text": "Hi"})
	if err != nil {
		log.Fatal(err)
	}
	m.Close()
	defer s.Close()
	out, err := s.Bake(context.Background(), core.Portable)
	if err != nil {
		log.Fatal(err)
	}
	raw, err := out.Bytes()
	if err != nil {
		log.Fatal(err)
	}
	if _, err = os.Stdout.Write(raw); err != nil {
		log.Fatal(err)
	}
}
