package pose

import "github.com/qiyuanhuakai/deziroslides/core/motion"

// Native and Web interpolate premultiplied colors before rounding channels.
type Color struct {
	Key, From, To string
	ramp          motion.ColorRamp
}

func (c *Color) Prepare() bool {
	var ok bool
	c.ramp, ok = motion.NewColorRamp(c.From, c.To)
	return ok
}
func (c *Color) At(r float64) string { return c.ramp.At(r, "") }
