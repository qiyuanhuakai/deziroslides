package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
)

// Resolve in picture space before applying the node's homography. Never
// change the layout slot, clip or resize pivot in the shared renderer frame.
func (e *nativeEditor) pictureWindow(n *stage.Node) (ui.Rect, bool) {
	if n.Kind != "image" && n.Kind != "svg" {
		return ui.Rect{}, false
	}
	if e.crop != nil && e.crop.node.ID == n.ID {
		return e.crop.window, true
	}
	if e.renderer == nil || n.Caption != "" && n.Style["captionPosition"] != "hidden" {
		return ui.Rect{}, false
	}
	_, visible, _ := e.renderer.PictureRects(n)
	// Keep missing-media placeholders selectable.
	if visible.W <= 0 || visible.H <= 0 || visible == (ui.Rect{W: n.Width, H: n.Height}) {
		return ui.Rect{}, false
	}
	return visible, true
}

// Outlines, handles, grouped selection and marquee must agree.
func (e *nativeEditor) interactionNode(n *stage.Node) *stage.Node {
	if box, ok := e.pictureWindow(n); ok {
		return partNode(n, box)
	}
	return n
}

// Ignore the empty margins of a fitted image, including during overlap
// cycling. Frame.Hit continues testing the objects underneath.
func (e *nativeEditor) insidePicture(n *stage.Node, x, y float32) bool {
	if n.Kind != "image" && n.Kind != "svg" {
		return true
	}
	u, v, ok := n.Local(x, y)
	if !ok {
		return false
	}
	b, limited := e.pictureWindow(n)
	return !limited || insideRect(b, u, v)
}
