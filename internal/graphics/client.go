//go:build !dzs_graphics

package graphics

import "github.com/egoist/mygo/ui"

// Plain Go builds can use unmodified upstream MyGo. Only builds with the
// native extension may claim to control adapter selection or measure submits.
const Supported = false

func ConfigureWindow(c Config) bool { return false }
func Observe(p *ui.Painter) *Frame  { return nil }
func Device(p *ui.Painter) Frame    { return Frame{Hardware: p.Accelerated(), Selection: "unavailable"} }
