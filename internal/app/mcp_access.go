package app

import (
	"fmt"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	agent "github.com/qiyuanhuakai/deziroslides/internal/mcp"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
)

// These capabilities come exclusively from the process owner. A client can
// name a preloaded source, but cannot make the server open an arbitrary file.
func parseLuaAccess(args []string) ([]string, agent.LuaAccess, error) {
	rest := []string{}
	a := agent.LuaAccess{Read: map[string]bool{}, Sources: map[string]string{}, Exports: map[string]bool{}}
	fail := func(flag string) ([]string, agent.LuaAccess, error) {
		return nil, agent.LuaAccess{}, fmt.Errorf("INVALID_ARGUMENT %s (see dzs mcp --help)", flag)
	}
	for i := 0; i < len(args); i++ {
		f := args[i]
		switch f {
		case "--allow-lua":
			if a.Enabled {
				return fail(f)
			}
			a.Enabled = true
		case "--read-lua", "--lua-source", "--allow-package", "--allow-generator", "--package", "--output-dir":
			i++
			if i >= len(args) || args[i] == "" || strings.HasPrefix(args[i], "-") {
				return fail(f)
			}
			v := args[i]
			switch f {
			case "--read-lua":
				scene, id, ok := strings.Cut(v, "/")
				if !ok || !contract.Key(scene) || !contract.Key(id) || a.Read[v] {
					return fail(f)
				}
				a.Read[v] = true
			case "--lua-source":
				name, path, ok := strings.Cut(v, "=")
				if !ok || !contract.Key(name) || a.Sources[name] != "" || len(a.Sources) >= 32 {
					return fail(f)
				}
				src, err := readAuthorSource(path)
				if err != nil {
					return nil, agent.LuaAccess{}, err
				}
				a.Sources[name] = src
			case "--allow-package", "--allow-generator":
				pkg, _, err := pkgmanager.Split(v)
				name, version, pinned := strings.Cut(pkg, "@")
				if _, exists := a.Exports[v]; exists || err != nil || !contract.Key(name) || pinned && !contract.Key(version) {
					return fail(f)
				}
				a.Exports[v] = f == "--allow-generator"
			default:
				rest = append(rest, f, v)
			}
		default:
			rest = append(rest, f)
		}
	}
	return rest, a, nil
}
