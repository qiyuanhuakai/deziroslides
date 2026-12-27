// Package graphics contains the device preference policy. The native build
// compiles this same file into a private copy of the pinned MyGo module.
package graphics

import (
	"slices"
	"sync"
)

const (
	Auto   = "auto"
	High   = "high"
	System = "system"
)

func Preference(s string) string {
	switch s {
	case High, System:
		return s
	}
	return Auto
}

// Adapter order comes from the OS (DXGI high performance or Vulkan device
// order). Do not infer performance from vendor names or PCI device IDs.
type Adapter struct {
	Name                        string
	Attached, Primary, Software bool
	Budget, Used                uint64
	DesktopPixels               uint64
}

type Choice struct {
	Mode, Reason, Preferred                       string
	RequestedHigh, OSOverride, PreferredAvailable bool
	Budget, Free, DesktopPixels                   uint64
}
type Config struct {
	Mode string
	// Recent includes only opt-in measurements for the same output setup.
	Recent []Cost
}
type Cost struct {
	Device   string
	Pixels   uint64
	Samples  int
	SubmitUS int64
}

func measured(c Config, a Adapter, pixels uint64) int64 {
	for _, row := range c.Recent {
		if row.Device == a.Name && row.Pixels == pixels && row.Samples >= 30 && row.SubmitUS > 0 {
			return row.SubmitUS
		}
	}
	return 0
}

// Order ranks compatible hardware. An empty order delegates to the existing
// platform device path. Low memory changes priority, never eligibility.
func Order(cfg Config, adapters []Adapter, explicit, ranked bool) (order []int, choice Choice) {
	mode := Preference(cfg.Mode)
	choice.Mode = mode
	choice.RequestedHigh = mode == High
	if explicit {
		choice.OSOverride = true
		choice.Reason = "system-override"
		return
	}
	if mode == System {
		choice.Reason = "system"
		return
	}
	var pixels uint64
	for i, a := range adapters {
		if a.Software {
			continue
		}
		order = append(order, i)
		pixels += a.DesktopPixels
	}
	choice.DesktopPixels = pixels
	if len(order) == 0 {
		choice.Reason = "no-hardware"
		return
	}
	high := order[0]
	choice.Preferred = adapters[high].Name
	choice.PreferredAvailable = ranked
	choice.Reason = "os-performance"
	if !ranked {
		choice.Reason = "platform-order"
	}
	if mode == Auto {
		// Reserve room for a swap chain, active surfaces and working masks.
		// Include the copy buffers needed by a GPU with no attached output.
		pressure := func(a Adapter) bool {
			count := uint64(7)
			if !a.Attached {
				count += 2
			}
			working := (96 << 20) + pixels*4*count
			return a.Budget > 0 && a.Budget-min(a.Budget, a.Used) < working
		}
		weight := func(a Adapter, rank int) int {
			w := 0
			if ranked {
				w = rank * 4
			}
			if !a.Primary {
				w++
			}
			if !a.Attached {
				w++
			}
			if pressure(a) {
				w += 1000
			}
			return w
		}
		slices.SortStableFunc(order, func(i, j int) int { return weight(adapters[i], i) - weight(adapters[j], j) })
		if pressure(adapters[high]) && order[0] != high {
			choice.Reason = "memory-pressure"
		}
		if !ranked && adapters[order[0]].Primary {
			choice.Reason = "display"
		}
		// Prefer measured costs only with comparable observations on both cards.
		// Keep the OS recommendation when differences are small.
		candidate := order[0]
		best := measured(cfg, adapters[candidate], pixels)
		for _, i := range order[1:] {
			if pressure(adapters[i]) {
				continue
			}
			if t := measured(cfg, adapters[i], pixels); t > 0 && best > 0 && t < best-best/5 {
				candidate, best = i, t
			}
		}
		if candidate != order[0] {
			choice.Reason = "measured"
			order = append([]int{candidate}, slices.DeleteFunc(order, func(i int) bool { return i == candidate })...)
		}
	}
	return
}

var state struct {
	sync.RWMutex
	config   Config
	decision Choice
	sealed   bool
}

// Configure runs before device prewarming. Keep the decision stable for
// the lifetime of the shared device and for its recovery attempts.
func Configure(c Config) bool {
	state.Lock()
	defer state.Unlock()
	if state.sealed {
		return false
	}
	c.Mode = Preference(c.Mode)
	c.Recent = slices.Clone(c.Recent)
	state.config = c
	return true
}
func Active() Config {
	state.Lock()
	defer state.Unlock()
	state.sealed = true
	c := state.config
	c.Mode = Preference(c.Mode)
	return c
}
func Selected(c Choice) { state.Lock(); state.decision = c; state.Unlock() }
func Decision() Choice  { state.RLock(); defer state.RUnlock(); return state.decision }
