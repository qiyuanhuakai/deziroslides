//go:build e2e

package main

import (
	_ "embed"
	"encoding/json"
	"github.com/egoist/mygo"
	"log"
	"os"
	"runtime"
	"time"
)

//go:embed frontend/tests/benchmark-desktop.js
var desktopBenchmark string

// Only compiled into the test binary. The page, thumbnails and click handlers
// are those of the editor. No benchmark bridge is exposed to user documents.
func init() {
	ready = append(ready, func(h *host) {
		if os.Getenv("SLIDES_BENCH") != "pages" {
			return
		}
		go func() {
			defer mygo.App.Quit()
			page := h.shell.Web.Peek().Page()
			deadline := time.Now().Add(30 * time.Second)
			active := false
			var peak uint64
			for time.Now().Before(deadline) {
				if !active {
					ok, _ := page.Eval(`document.readyState==="complete"&&document.querySelectorAll(".slide-list .page").length===100&&!!document.querySelector(".paper [data-id=marker]")`)
					if ok == true {
						if _, e := page.Eval(desktopBenchmark); e != nil {
							log.Fatal(e)
						}
						active = true
						deadline = time.Now().Add(150 * time.Second)
					}
					time.Sleep(15 * time.Millisecond)
					continue
				}
				var stats runtime.MemStats
				runtime.ReadMemStats(&stats)
				peak = max(peak, stats.HeapAlloc)
				s, _ := page.Eval(`window.desktopBenchResult || ""`)
				if raw, ok := s.(string); ok && raw != "" {
					var report O
					if e := json.Unmarshal([]byte(raw), &report); e != nil {
						log.Fatal(e)
					}
					if report["error"] != nil {
						log.Fatal(report["error"])
					}
					report["peakGoHeapBytes"] = peak
					if e := json.NewEncoder(os.Stdout).Encode(report); e != nil {
						log.Fatal(e)
					}
					return
				}
				time.Sleep(150 * time.Millisecond)
			}
			if !active {
				log.Fatal("editor failed to load the 100-page fixture")
			}
			log.Fatal("desktop benchmark did not settle")
		}()
	})
}
