package app

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	uninstallKey    = `Software\Microsoft\Windows\CurrentVersion\Uninstall\io.github.qiyuanhuakai.deziroslides`
	classesKey      = `Software\Classes\`
	explorerExts    = `Software\Microsoft\Windows\CurrentVersion\Explorer\FileExts\`
	capabilitiesKey = `Software\DeziroSlides\Capabilities`
	applicationKey  = classesKey + `Applications\DeziroSlides.exe`
	// Advance this marker when an icon resource or registration changes.
	// Installed copies keep the same path across in-app upgrades.
	associationVersion = "3"
)

// NSIS and the first GUI launch after an in-app update use the same registration.
// Development builds and copies outside the install directory must not claim files.
func init() {
	cli = append(cli, func(args []string) bool {
		if len(args) != 2 || args[0] != "--register-file-types" {
			return false
		}
		if err := registerInstalledTypes(args[1], true); err != nil {
			log.Fatal(err)
		}
		return true
	})
	ready = append(ready, func(h *host) {
		if err := registerInstalledTypes(h.prefs.Language, false); err != nil {
			log.Printf("File associations: %v", err)
		}
	})
}

func registerInstalledTypes(language string, installer bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	changed, err := ensureFileTypes(registry.CURRENT_USER, registry.LOCAL_MACHINE, exe, language, installer)
	if changed && err == nil {
		refreshShellIcons(exe)
	}
	return err
}

// Explorer caches both the file class and the link target. The updater
// replaces the executable in place without recreating the Start menu link.
func refreshShellIcons(exe string) {
	notify := windows.NewLazySystemDLL("shell32.dll").NewProc("SHChangeNotify")
	notify.Call(0x08000000, 0, 0, 0) // SHCNE_ASSOCCHANGED, SHCNF_IDLIST
	update := func(path string) {
		if p, err := windows.UTF16PtrFromString(path); err == nil {
			notify.Call(0x2000, 5, uintptr(unsafe.Pointer(p)), 0) // SHCNE_UPDATEITEM, SHCNF_PATHW
			runtime.KeepAlive(p)
		}
	}
	update(exe)
	for _, folder := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Programs, windows.FOLDERID_Desktop} {
		if dir, err := windows.KnownFolderPath(folder, 0); err == nil {
			link := filepath.Join(dir, "DeziroSlides.lnk")
			if _, err := os.Stat(link); err == nil {
				update(link)
			}
		}
	}
}

func readAssociationValue(root registry.Key, path, name string) (string, error) {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	value, _, err := k.GetStringValue(name)
	return value, err
}

// A base ProgID is a fallback, never a replacement for a user's selection.
// Fail closed for unreadable keys. Explorer owns its per-user choices and hashes.
func unassignedExtension(user, machine registry.Key, ext string) bool {
	for _, root := range []registry.Key{user, machine} {
		value, err := readAssociationValue(root, classesKey+ext, "")
		if value != "" || (err != nil && !errors.Is(err, registry.ErrNotExist)) {
			return false
		}
	}
	for _, suffix := range []string{`\UserChoice`, `\UserChoiceLatest`} {
		k, err := registry.OpenKey(user, explorerExts+ext+suffix, registry.QUERY_VALUE)
		if err == nil {
			k.Close()
			return false
		}
		if !errors.Is(err, registry.ErrNotExist) {
			return false
		}
	}
	return true
}

func setAssociationValue(root registry.Key, path, name, value string) error {
	k, _, err := registry.CreateKey(root, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(name, value)
}

func ensureFileTypes(user, machine registry.Key, exe, language string, installer bool) (bool, error) {
	dir, err := readAssociationValue(user, uninstallKey, "InstallLocation")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return false, err
	}
	if dir == "" || !strings.EqualFold(filepath.Clean(exe), filepath.Join(dir, "DeziroSlides.exe")) {
		if installer {
			return false, errors.New("not running from the registered install directory")
		}
		return false, nil
	}
	if !installer {
		if schema, _ := readAssociationValue(user, uninstallKey, "FileAssociationVersion"); schema == associationVersion {
			return false, nil
		}
	}
	t := (desktop.Prefs{Language: language}).T
	quoted := `"` + exe + `"`
	open := quoted + ` "%1"`
	// Update our own commands and capabilities on repair installs. A pre-DZS
	// installer might not have created any of these entries.
	put := func(path, name, value string) {
		if err == nil {
			err = setAssociationValue(user, path, name, value)
		}
	}
	put(applicationKey, "FriendlyAppName", "DeziroSlides")
	put(applicationKey+`\shell\open\command`, "", open)
	put(capabilitiesKey, "ApplicationName", "DeziroSlides")
	put(capabilitiesKey, "ApplicationDescription", t("shellDescription"))
	put(capabilitiesKey, "ApplicationIcon", quoted+",0")
	for _, ty := range []struct {
		ext, kind string
		icon      int
	}{{".dzs", "Presentation", 2}, {".dzst", "Template", 3}, {".dzss", "Scene", 4}, {".dzsp", "Extension", 1}} {
		id := "DeziroSlides." + ty.kind + ".1"
		put(classesKey+id, "", t("shell"+ty.kind))
		put(classesKey+id+`\DefaultIcon`, "", fmt.Sprintf("%s,-%d", quoted, ty.icon))
		put(classesKey+id+`\shell\open\command`, "", open)
		put(classesKey+ty.ext+`\OpenWithProgids`, id, "")
		put(applicationKey+`\SupportedTypes`, ty.ext, "")
		put(capabilitiesKey+`\FileAssociations`, ty.ext, id)
		if unassignedExtension(user, machine, ty.ext) {
			put(classesKey+ty.ext, "", id)
			put(uninstallKey, ty.ext, id)
		}
	}
	put(`Software\RegisteredApplications`, "DeziroSlides", capabilitiesKey)
	// Mark completion last. An interrupted repair can be retried on next launch.
	put(uninstallKey, "FileAssociationVersion", associationVersion)
	return true, err
}
