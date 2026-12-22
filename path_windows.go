package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// NSIS strings are bounded. Use the registry API directly so long paths and
// unexpanded environment references survive installation and removal.
func init() {
	cli = append(cli, func(args []string) bool {
		if len(args) != 1 || (args[0] != "--install-cli-path" && args[0] != "--remove-cli-path") {
			return false
		}
		exe, err := os.Executable()
		if err != nil {
			log.Fatal(err)
		}
		changed, err := manageCLIPath(registry.CURRENT_USER, filepath.Dir(exe), args[0] == "--install-cli-path")
		if err != nil {
			log.Fatal(err)
		}
		if changed {
			name, _ := windows.UTF16PtrFromString("Environment")
			// HWND_BROADCAST, WM_SETTINGCHANGE, SMTO_ABORTIFHUNG
			windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(0xffff, 0x1a, 0, uintptr(unsafe.Pointer(name)), 2, 2000, 0)
		}
		return true
	})
}

func sameDirectory(a, b string) bool {
	a = strings.Trim(strings.TrimSpace(a), `"`)
	if a == "" || b == "" {
		return false
	}
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func manageCLIPath(root registry.Key, dir string, install bool) (bool, error) {
	app, err := registry.OpenKey(root, uninstallKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer app.Close()
	location, _, err := app.GetStringValue("InstallLocation")
	if err != nil || !sameDirectory(location, dir) {
		return false, errors.New("not the installed application")
	}
	bin := filepath.Join(dir, "bin")
	if strings.Contains(bin, ";") {
		return false, errors.New("cannot add a directory containing a semicolon to PATH")
	}
	owned, _, err := app.GetStringValue("CLIPath")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return false, err
	}
	if !install && !sameDirectory(owned, bin) {
		return false, nil
	}
	env, _, err := registry.CreateKey(root, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer env.Close()
	path, kind, err := env.GetStringValue("Path")
	missing := errors.Is(err, registry.ErrNotExist)
	if missing {
		kind = registry.EXPAND_SZ
	} else if err != nil {
		return false, err
	}
	parts := strings.Split(path, ";")
	found := -1
	for i, part := range parts {
		match := sameDirectory(part, bin)
		if install && !match && kind == registry.EXPAND_SZ && strings.Contains(part, "%") {
			if expanded, e := registry.ExpandString(part); e == nil {
				match = sameDirectory(expanded, bin)
			}
		}
		if match {
			found = i
		}
	}
	if install {
		if found >= 0 {
			return false, nil
		}
		if err := app.SetStringValue("CLIPath", bin); err != nil {
			return false, err
		}
		if path != "" {
			path += ";"
		}
		path += bin
	} else {
		if found < 0 {
			return false, nil
		}
		path = strings.Join(append(parts[:found], parts[found+1:]...), ";")
	}
	if path == "" {
		err = env.DeleteValue("Path")
	} else if kind == registry.EXPAND_SZ {
		err = env.SetExpandStringValue("Path", path)
	} else {
		err = env.SetStringValue("Path", path)
	}
	if err != nil {
		if install && owned == "" {
			_ = app.DeleteValue("CLIPath")
		}
		return false, fmt.Errorf("update user PATH: %w", err)
	}
	if !install {
		_ = app.DeleteValue("CLIPath")
	}
	return true, nil
}
