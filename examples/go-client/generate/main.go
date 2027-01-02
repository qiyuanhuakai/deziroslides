package main

import (
	"context"
	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/luaext"
	"github.com/qiyuanhuakai/deziroslides/luahost"
	"log"
	"os"
)

func main() {
	if luahost.ServeWorker() {
		return
	}
	if len(os.Args) != 4 {
		log.Fatal("expected --approve-leaf-reveal or --approve-alignment, package, input")
	}
	var pkg, export string
	switch os.Args[1] {
	case "--approve-leaf-reveal":
		pkg, export = "org.deziro.leaves", "leaf-reveal"
	case "--approve-alignment":
		pkg, export = "org.deziro.bioinformatics", "alignment"
	default:
		log.Fatal("approve one known export")
	}
	ctx := context.Background()
	file, err := os.Open(os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	info, err := file.Stat()
	if err != nil {
		log.Fatal(err)
	}
	p, err := dzsp.Open(file, info.Size(), dzsp.AllowExtensions())
	file.Close()
	if err != nil {
		log.Fatal(err)
	}
	defer p.Close()
	if p.Identity().ID != pkg {
		log.Fatal("unexpected package")
	}
	input, err := os.ReadFile(os.Args[3])
	if err != nil {
		log.Fatal(err)
	}
	var v core.Object
	if err = contract.Decode(input, &v, 1<<20); err != nil {
		log.Fatal(err)
	}
	grant, err := p.GrantFor(export, "sample", v)
	if err != nil {
		log.Fatal(err)
	}
	engine := core.New()
	defer engine.Close()
	host := luaext.New(ctx, luahost.Process, luahost.Limits{})
	defer host.Close()
	m, err := dzsp.Mount(ctx, engine, p, dzsp.Options{Scope: "sample", Grants: []dzsp.Grant{grant}, Executor: host})
	if err != nil {
		log.Fatal(err)
	}
	defer m.Close()
	s, err := engine.Build(ctx, pkg+"/"+export, v)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	doc, err := s.Bake(ctx, core.Portable)
	if err != nil {
		log.Fatal(err)
	}
	raw, err := doc.Bytes()
	if err != nil {
		log.Fatal(err)
	}
	if _, err = os.Stdout.Write(raw); err != nil {
		log.Fatal(err)
	}
}
