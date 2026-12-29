package stage

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
	"math"
	"sync"
)

// This fixed set is compiled from application code. A document can only
// select a mode and supply bounded numbers, colors and existing objects.
var layerProgram = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main
var Mode int
var Count int
var Dir vec2
var Tint vec4
var Gain float
var Period float
var Pattern int
var Seed float
func Fragment(dst vec4,pos vec2)vec4{
  a:=image0At(pos)
  if Mode==0 {
     b:=image1At(pos)
     return a+b*(1-a.a)
  }
  if Mode==1 {
     v:=a*0.227027
     v+=(image0Sample(pos+Dir*1.384615)+image0Sample(pos-Dir*1.384615))*0.316216
     v+=(image0Sample(pos+Dir*3.230769)+image0Sample(pos-Dir*3.230769))*0.070270
     return v
  }
  if Mode==2 {
     coverage:=min(1,a.a*Gain)
     return vec4(Tint.rgb*coverage,coverage)
  }
  if Mode==3 {
     v:=image1At(pos).a
     if Gain>0 {v=1-v}
     return a*v
  }
  if Mode==4 {
     sum:=a
     for i:=1;i<16;i++ {
       if i<Count {sum+=image0Sample(pos-Dir*(float(i)/float(Count-1)))}
     }
     return sum/float(Count)
  }
  if Mode==5 {
     xy:=pos/Period
     t:=clamp(1-4*abs(fract((xy.x+xy.y)*0.5)-0.5),0,1)
     if Pattern==1 {
        k:=mod(dot(floor(xy),vec2(37,101))+Seed,251)
        t=mod(k*k+17*k,251)/251
     }
     if Pattern==2 {t=mod(floor(xy.x)+floor(xy.y),2)}
     return vec4(mix(a.rgb,Tint.rgb*a.a,Gain*t),a.a)
  }
  return a*Gain
}
`)
})

// Each pass reads only finished surfaces. No stage can sample its own
// output. MyGo retains source textures for the submitted draw commands.
func (r *Renderer) gpuComposite(p *ui.Painter, b layerBox, run *CompositeRun, draw func(*ui.Painter)) *ui.Bitmap {
	canvas := func(fn func(*ui.Painter)) *ui.Bitmap {
		cv := ui.NewCanvas(b.w, b.h)
		cv.Draw(p, fn)
		return cv.Bitmap()
	}
	pass := func(kind int, a, other *ui.Bitmap, values map[string]any) *ui.Bitmap {
		if values == nil {
			values = map[string]any{}
		}
		values["Mode"] = kind
		return canvas(func(cp *ui.Painter) {
			layerProgram().Draw(cp, ui.Rect{W: float32(b.w), H: float32(b.h)}, shader.Options{Images: [4]*ui.Bitmap{a, other}, Uniforms: values})
		})
	}
	blur := func(a *ui.Bitmap, radius float32) *ui.Bitmap {
		if radius < .35 {
			return a
		}
		// Two separable taps per side with bilinear sampling approximate a
		// nine-tap kernel. Split wide kernels to keep a continuous footprint.
		count := min(3, 1+int(radius/6))
		distance := radius / (float32(math.Sqrt(float64(count))) * 1.69)
		for range count {
			a = pass(1, a, nil, map[string]any{"Dir": [2]float32{distance, 0}})
			a = pass(1, a, nil, map[string]any{"Dir": [2]float32{0, distance}})
		}
		return a
	}
	src := canvas(draw)
	var glow *ui.Bitmap
	merge := func() {
		if glow != nil {
			src = pass(0, src, glow, nil)
			glow = nil
		}
	}
	for _, e := range run.Effects {
		target := &src
		if e["scope"] == "effect" {
			if glow == nil {
				continue
			}
			target = &glow
		} else {
			merge()
		}
		switch e["kind"] {
		case "glow":
			halo := blur(src, b.scale*value(e, "radius", 8))
			glow = pass(2, halo, nil, map[string]any{"Tint": colorOf(e["color"], "#65E6F4", 1), "Gain": value(e, "strength", 1.45)})
		case "blur":
			*target = blur(*target, b.scale*value(e, "radius", 8))
		case "motionBlur":
			x, y := value(e, "dx", 0)*b.scale, value(e, "dy", 0)*b.scale
			if math.Hypot(float64(x), float64(y)) >= .5 {
				*target = pass(4, *target, nil, map[string]any{"Count": int(value(e, "samples", 8)), "Dir": [2]float32{x, y}})
			}
		case "mask":
			mask := canvas(func(cp *ui.Painter) { r.drawMask(cp, b, run, e) })
			mask = blur(mask, b.scale*value(e, "feather", 0))
			invert := 0.
			if e["invert"] == true {
				invert = 1
			}
			*target = pass(3, *target, mask, map[string]any{"Gain": invert})
		case "texture":
			*target = pass(5, *target, nil, map[string]any{"Tint": colorOf(e["color"], "#FFFFFF", 1), "Gain": value(e, "opacity", .4), "Period": b.scale * value(e, "period", 10), "Pattern": patternCode(e), "Seed": value(e, "seed", 1)})
		case "blend":
			// Backdrop-dependent blends use the common backdrop compositor.
			src = pass(6, src, nil, map[string]any{"Gain": value(e, "opacity", 1)})
		}
	}
	merge()
	return src
}
