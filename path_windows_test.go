package main

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestCLIPathOwnership(t *testing.T) {
	const dir = `C:\安装 测试\DeziroSlides`
	bin := filepath.Join(dir, "bin")
	for _, existing := range []string{"", `%USERPROFILE%\bin;;D:\My Tools;` + strings.Repeat(`C:\LongPath;`, 250), `D:\External;"` + strings.ToLower(bin) + `\"`} {
		t.Run("user", func(t *testing.T) {
			user := associationRoot(t)
			if err := setAssociationValue(user, uninstallKey, "InstallLocation", dir); err != nil {
				t.Fatal(err)
			}
			env, _, err := registry.CreateKey(user, "Environment", registry.ALL_ACCESS)
			if err != nil {
				t.Fatal(err)
			}
			defer env.Close()
			if existing != "" {
				if err := env.SetExpandStringValue("Path", existing); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = manageCLIPath(user, `C:\wrong`, true); err == nil {
				t.Fatal("accepted another installation")
			}
			owned := !strings.Contains(existing, "External")
			for i := 0; i < 2; i++ {
				changed, err := manageCLIPath(user, dir, true)
				if err != nil || changed != (i == 0 && owned) {
					t.Fatal(i, changed, err)
				}
			}
			value, kind, err := env.GetStringValue("Path")
			if err != nil || kind != registry.EXPAND_SZ || !strings.Contains(strings.ToLower(value), strings.ToLower(bin)) {
				t.Fatal(kind, err)
			}
			if err = env.SetExpandStringValue("Path", value+`;D:\added-later`); err != nil {
				t.Fatal(err)
			}
			changed, err := manageCLIPath(user, dir, false)
			if err != nil || changed != owned {
				t.Fatal(changed, err)
			}
			got, kind, err := env.GetStringValue("Path")
			want := `D:\added-later`
			if existing != "" {
				want = existing + ";" + want
			}
			if err != nil || kind != registry.EXPAND_SZ || got != want {
				t.Fatalf("path was altered: got %q want %q", got, want)
			}
		})
	}
}
