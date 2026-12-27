//go:build dzs_graphics

package graphics

import "github.com/egoist/mygo/ui"

const Supported = true

func ConfigureWindow(c Config) bool {
	recent := make([]ui.GPUCost, len(c.Recent))
	for i, row := range c.Recent {
		recent[i] = ui.GPUCost(row)
	}
	return ui.ConfigureGraphics(Preference(c.Mode), recent)
}
func Observe(p *ui.Painter) *Frame { return (*Frame)(p.ObserveGraphics()) }
func Device(p *ui.Painter) Frame   { return Frame(p.GraphicsDevice()) }
