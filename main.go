// DeziroSlides builds both the native editor and the dzs command at the module root.
package main

import (
	"embed"
	"os"

	"github.com/qiyuanhuakai/deziroslides/internal/app"
)

//go:embed all:frontend/dist frontend/package.json docs/icon.png
//go:embed examples/traversal.deziro.json examples/geometry.deziro.json examples/explore.deziro.json
var assets embed.FS

// Keep the directory structure used by the skill's relative links. The
// self-contained application update also carries these files.
//
//go:embed skills/deziro-assembly-animator
//go:embed docs/cli.md docs/formulas.md docs/interactive.md docs/interactive.en.md docs/mcp.md docs/playhead.md
//go:embed examples/dzs/geometry.dzs examples/dzs/minimal.dzss examples/dzs/minimal.dzst
//go:embed examples/explore.deziro.json examples/geometry.deziro.json examples/motion-plan.json examples/route.deziro.json examples/typst.deziro.json
//go:embed scripts/mcp-client.mjs scripts/mcp-explore.mjs scripts/mcp-guide.mjs scripts/mcp-motion.mjs scripts/mcp-workflows.mjs
var bundledSkill embed.FS

// Release builds set this with -X main.version.
var version string

func main() {
	app.Run(os.Args[1:], version, assets, bundledSkill)
}
