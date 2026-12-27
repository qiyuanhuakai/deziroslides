package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// Keep this separate from both the slide document and presentation
// preferences. The latter also travel to the presentation windows.
func workspacePath() string {
	if path := prefsPath(); path != "" {
		return filepath.Join(filepath.Dir(path), "workspaces.json")
	}
	return ""
}

// Coalesce splitter drags. A close before the delay expires still writes
// the last known good layout. Never write during initial mounting.
func bindWorkspaceFile(w *desktop.Shell, path string) func() {
	if path == "" {
		return func() {}
	}
	var saved desktop.WorkspaceProfiles
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &saved) == nil {
		w.RestoreWorkspaces(saved)
	}
	last := w.LayoutSnapshot()
	var cancel func()
	flush := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		current := w.LayoutSnapshot()
		if current.Equal(last) {
			return
		}
		data, err := json.MarshalIndent(current, "", "  ")
		if err == nil {
			err = os.MkdirAll(filepath.Dir(path), 0700)
		}
		if err == nil {
			err = store.AtomicWrite(path, data)
		}
		if err != nil {
			log.Printf("workspace layout: %v", err)
			return
		}
		last = current
	}
	w.LayoutChanged = func(current desktop.WorkspaceProfiles) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if !current.Equal(last) {
			cancel = ui.Current().After(350*time.Millisecond, func() { cancel = nil; flush() })
		}
	}
	return flush
}
