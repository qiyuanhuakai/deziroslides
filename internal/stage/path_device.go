package stage

import (
	"image"
	"runtime"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// The shader sees one small stream of ordered line spans at a time. It
// never creates a path bitmap. Strokes take the distance to the nearest
// segment, so round joins and translucent crossings are shaded only once.
// A polygon adds exact signed areas clipped to the pixel square.
var pathShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main
// deziroslides:coverage/padded-v1
var Edges [512]vec4

func area(q vec4,p vec2) float {
  v:=q.zw-q.xy
  d:=p-q.xy
  t:=clamp((d.y+vec2(-0.5,0.5))/v.y,vec2(0),vec2(1))
  span:=(t.y-t.x)*abs(v.y)
  x:=d.x+0.5-t*v.x
  a:=min(x.x,x.y)
  b:=max(x.x,x.y)
  if a>=1.0 {return span}
  if b<=0.0 {return 0}
  if b-a<0.0001 {return span*clamp((a+b)*0.5,0.0,1.0)}
  lo:=max(0.0,a)
  hi:=min(1.0,b)
  return span*((hi-lo)*(lo+hi)*0.5+max(0.0,b-1.0))/(b-a)
}

func distance2(q vec4,p vec2) float {
  v:=q.zw-q.xy
  d:=p-q.xy
  u:=d-v*clamp(dot(v,d)/max(dot(v,v),0.0000001),0.0,1.0)
  return dot(u,u)
}

func Fragment(dst vec4,pos vec2)vec4{
 q:=pos*pixelScale()-vec2(1)
 if q.x<0 || q.y<0 || q.x>=instanceData(10) || q.y>=instanceData(11){return vec4(0)}
 p:=q+vec2(instanceData(8),instanceData(9))
 radius:=instanceData(4)
 value:=instanceData(5)
 offset:=int(instanceData(6))
 count:=int(instanceData(7))
 if radius<0 {p=p.yx}
 if radius>0 {
    near:=10000000.0
    for i:=0;i<count;i++{
       near=min(near,distance2(Edges[offset+i],p))
    }
    value=clamp(radius+0.5-sqrt(near),0.0,min(1.0,radius*2.0))
 }else{
    for i:=0;i<count;i++{
       value+=area(Edges[offset+i],p)
    }
    value=min(1.0,abs(value))
 }
 a:=value*instanceData(3)
 return vec4(vec3(instanceData(0),instanceData(1),instanceData(2))*a,a)
}
`)
})

type pathDevice struct {
	p            *ui.Painter
	inv          ui.Matrix
	scale        float32
	values       *shader.Values
	lines        shader.Uniform
	edges, data  []float32
	rects        []ui.Rect
	spans, draws int
}

func (d *pathDevice) begin(p *ui.Painter, view ui.Matrix) {
	d.p, d.inv, d.scale = p, inverseTrace(view), 1/p.Scale()
	d.spans, d.draws = 0, 0
}
func (d *pathDevice) emit(b image.Rectangle, ink pathStyle, base float32, edges []pathEdge) {
	if len(d.edges)/4+len(edges) > pathMaxEdges || len(d.rects) >= 2048 {
		d.flush()
	}
	x, y := float32(b.Min.X), float32(b.Min.Y)
	c := ink.color
	// One transparent pixel around each span keeps its core away
	// from the quad's outer coverage samples, even at fractional DPI.
	d.rects = append(d.rects, ui.Rect{X: (x - 1) * d.scale, Y: (y - 1) * d.scale, W: float32(b.Dx()+2) * d.scale, H: float32(b.Dy()+2) * d.scale})
	d.data = append(d.data, float32(c.R)/255, float32(c.G)/255, float32(c.B)/255, float32(c.A)/255, ink.radius, base, float32(len(d.edges)/4), float32(len(edges)), x, y, float32(b.Dx()), float32(b.Dy()))
	for _, e := range edges {
		a := e.line
		d.edges = append(d.edges, a.x, a.y, a.u, a.v)
	}
}
func (d *pathDevice) flush() {
	if len(d.rects) == 0 {
		return
	}
	sh := pathShader()
	if d.values == nil {
		d.values = sh.NewValues()
		d.lines = sh.Uniform("Edges")
	}
	d.values.Floats(d.lines, d.edges...)
	d.p.Transform(d.inv, func() {
		sh.DrawInstances(d.p, shader.Instances{Rects: d.rects, Data: d.data, Stride: 12}, shader.Options{Values: d.values})
	})
	d.draws++
	d.spans += len(d.rects)
	d.rects, d.data, d.edges = d.rects[:0], d.data[:0], d.edges[:0]
}

// The D3D driver can defer native compilation until the first draw even
// after the platform shader has finished compiling. Prime one transparent
// pixel on the opening view, before the first click starts the clock.
func (r *Renderer) PrepareAudience(plan *store.Plan) {
	r.PrewarmTraces = true
	_, r.stream.warm = playbackShaders(plan)
}

func (c *pathStream) prime(p *ui.Painter, box ui.Rect) {
	if !c.warm || !p.Accelerated() {
		return
	}
	c.warm = false
	if runtime.GOOS == "windows" {
		// Standalone playback can bypass editor indexing. Touch the
		// general shader with a transparent transformed bitmap while
		// the audience window starts, before the first animated slide.
		k := 1 / p.Scale()
		p.Transform(ui.Matrix{A: 1, D: 1, B: .25, X: box.X + k, Y: box.Y + k}, func() {
			p.ImageRegion(ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1, 1))), ui.Rect{W: 1, H: 1}, ui.Rect{W: 4 * k, H: 4 * k}, ui.ImageOptions{})
		})
	}
	x, y := pathCeil(box.X*p.Scale()), pathCeil(box.Y*p.Scale())
	c.device.begin(p, ui.Matrix{A: 1, D: 1})
	c.device.emit(image.Rect(x, y, x+1, y+1), pathStyle{}, 0, nil)
	c.device.flush()
	c.device.p = nil
}
