// DeziroSlides builds both the native editor and the dzs command at the module root.
package main

import (
	"embed"
	"os"

	"github.com/qiyuanhuakai/deziroslides/internal/app"
	"github.com/qiyuanhuakai/deziroslides/luahost"
)

//go:embed all:frontend/dist frontend/package.json docs/icon.png
var assets embed.FS

// Keep the directory structure used by the skill's relative links. The
// self-contained application update also carries these files.
//
//go:embed skills/deziro-assembly-animator
//go:embed docs/cli.md docs/packages.md docs/formulas.md docs/interactive.md docs/interactive.en.md docs/mcp.md docs/playhead.md
//go:embed docs/lua.md docs/playback-controls.md docs/recorded-events.md docs/visual-stories.md docs/library.md
var bundledSkill embed.FS

// Release builds set this with -X main.version.
var version string

func main() {
	if luahost.ServeWorker() {
		return
	}
	app.Run(os.Args[1:], version, assets, bundledSkill)
}
