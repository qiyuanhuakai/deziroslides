// Package testpacks makes local test installs. Never link it into an app.
package testpacks

import (
	"context"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"os"
	"path/filepath"
)

func Run(m interface{ Run() int }) int {
	cleanup := Setup(filepath.Join("..", ".."))
	defer cleanup()
	return m.Run()
}
func Setup(repo string) func() {
	tmp, err := os.MkdirTemp("", "dzs-examples-")
	if err != nil {
		panic(err)
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(tmp)
		}
	}()
	if err := os.Setenv("DZS_PACKAGE_DIR", tmp); err != nil {
		panic(err)
	}
	ctx := context.Background()
	for _, slug := range []string{"mathematics", "academic", "physics", "motion", "data-visualization", "computer-science"} {
		dir := os.DirFS(filepath.Join(repo, "examples", "extensions", slug))
		b, err := dzsp.PackFS(ctx, dir)
		if err != nil {
			panic(slug + " " + err.Error())
		}
		if _, err = pkgmanager.User().Install(ctx, b); err != nil {
			panic(slug + " " + err.Error())
		}
	}
	ok = true
	return func() { os.RemoveAll(tmp) }
}
