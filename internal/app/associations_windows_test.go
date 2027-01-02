package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"golang.org/x/sys/windows/registry"
)

// Real Windows registry semantics, entirely below a fresh private test key.
// Neither Classes nor Explorer's live choices are accessed by these tests.
func associationRoot(t *testing.T) registry.Key {
	t.Helper()
	path := `Software\DeziroSlides-Test-` + uuid.NewString()
	root, exists, err := registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS)
	if err != nil || exists {
		t.Fatalf("cannot prepare isolated registry key: %v", err)
	}
	t.Cleanup(func() {
		var remove func(registry.Key)
		remove = func(k registry.Key) {
			names, err := k.ReadSubKeyNames(-1)
			if err != nil {
				t.Error(err)
				return
			}
			for _, name := range names {
				child, err := registry.OpenKey(k, name, registry.ALL_ACCESS)
				if err != nil {
					t.Error(err)
					continue
				}
				remove(child)
				child.Close()
				if err := registry.DeleteKey(k, name); err != nil {
					t.Error(err)
				}
			}
		}
		remove(root)
		root.Close()
		if err := registry.DeleteKey(registry.CURRENT_USER, path); err != nil {
			t.Error(err)
		}
	})
	return root
}

func TestFileAssociationLifecycle(t *testing.T) {
	user, machine := associationRoot(t), associationRoot(t)
	dir := filepath.Join(t.TempDir(), "含 空格")
	exe := filepath.Join(dir, "DeziroSlides.exe")
	require := func(path, name, want string) {
		t.Helper()
		if v, err := readAssociationValue(user, path, name); err != nil || v != want {
			t.Fatalf("%s (%s): %q %v, want %q", path, name, v, err, want)
		}
	}
	run := func(file string, installer, wantChange bool) {
		t.Helper()
		if changed, err := ensureFileTypes(user, machine, file, "zh", installer); err != nil || changed != wantChange {
			t.Fatalf("update %s: %v, %v", file, changed, err)
		}
	}
	run(exe, false, false)
	if err := setAssociationValue(user, uninstallKey, "InstallLocation", dir); err != nil {
		t.Fatal(err)
	}
	run(filepath.Join(t.TempDir(), "DeziroSlides.exe"), false, false)
	run(filepath.Join(dir, "copy.exe"), false, false)
	if _, err := ensureFileTypes(user, machine, os.Args[0], "zh", true); err == nil {
		t.Fatal("uninstalled caller accepted")
	}
	if _, err := readAssociationValue(user, classesKey+".dzs", ""); !errors.Is(err, registry.ErrNotExist) {
		t.Fatal(err)
	}
	// First start of an older installation that only replaced its executable.
	run(exe, false, true)
	require(uninstallKey, "FileAssociationVersion", associationVersion)
	require(`Software\RegisteredApplications`, "DeziroSlides", capabilitiesKey)
	require(applicationKey+`\shell\open\command`, "", `"`+exe+`" "%1"`)
	for ext, kind := range map[string]string{".dzs": "Presentation", ".dzst": "Template", ".dzss": "Scene", ".dzsp": "Extension"} {
		id := "DeziroSlides." + kind + ".1"
		require(classesKey+ext, "", id)
		require(uninstallKey, ext, id)
		require(classesKey+id+`\shell\open\command`, "", `"`+exe+`" "%1"`)
		require(classesKey+ext+`\OpenWithProgids`, id, "")
		require(applicationKey+`\SupportedTypes`, ext, "")
		require(capabilitiesKey+`\FileAssociations`, ext, id)
	}
	require(classesKey+"DeziroSlides.Presentation.1", "", "DeziroSlides 文稿")
	require(classesKey+"DeziroSlides.Extension.1", "", "DeziroSlides 组件包")
	require(classesKey+`DeziroSlides.Presentation.1\DefaultIcon`, "", `"`+exe+`",-2`)
	if err := setAssociationValue(user, classesKey+".dzs", "", "Foreign.Reader"); err != nil {
		t.Fatal(err)
	}
	run(exe, false, false)
	// v0.2 installs already had associations. After replacing the icon
	// resources these installs need exactly one refresh, too.
	if err := setAssociationValue(user, uninstallKey, "FileAssociationVersion", "1"); err != nil {
		t.Fatal(err)
	}
	run(exe, false, true)
	require(uninstallKey, "FileAssociationVersion", associationVersion)
	require(classesKey+".dzs", "", "Foreign.Reader")
	run(exe, false, false)
	run(exe, true, true)
	require(classesKey+".dzs", "", "Foreign.Reader")
}

func TestFileAssociationRetainsPriorChoices(t *testing.T) {
	for _, tc := range []struct {
		name        string
		path, field string
		system      bool
	}{
		{"system", classesKey + ".dzs", "", true},
		{"personal", classesKey + ".dzs", "", false},
		{"explorer", explorerExts + `.dzs\UserChoice`, "ProgId", false},
		{"newExplorer", explorerExts + `.dzs\UserChoiceLatest\ProgId`, "ProgId", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user, machine := associationRoot(t), associationRoot(t)
			dir := t.TempDir()
			prior := user
			if tc.system {
				prior = machine
			}
			if err := setAssociationValue(user, uninstallKey, "InstallLocation", dir); err != nil {
				t.Fatal(err)
			}
			if err := setAssociationValue(prior, tc.path, tc.field, "Foreign.Reader"); err != nil {
				t.Fatal(err)
			}
			if err := setAssociationValue(user, classesKey+`.dzs\OpenWithProgids`, "Foreign.Reader", ""); err != nil {
				t.Fatal(err)
			}
			if _, err := ensureFileTypes(user, machine, filepath.Join(dir, "DeziroSlides.exe"), "en", true); err != nil {
				t.Fatal(err)
			}
			if v, err := readAssociationValue(prior, tc.path, tc.field); err != nil || v != "Foreign.Reader" {
				t.Fatalf("prior choice lost: %s, %v", v, err)
			}
			if _, err := readAssociationValue(user, uninstallKey, ".dzs"); !errors.Is(err, registry.ErrNotExist) {
				t.Fatal("installer claimed prior default")
			}
			if tc.name != "personal" {
				if _, err := readAssociationValue(user, classesKey+".dzs", ""); !errors.Is(err, registry.ErrNotExist) {
					t.Fatal("unexpected new fallback")
				}
			}
			for _, id := range []string{"Foreign.Reader", "DeziroSlides.Presentation.1"} {
				if _, err := readAssociationValue(user, classesKey+`.dzs\OpenWithProgids`, id); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
