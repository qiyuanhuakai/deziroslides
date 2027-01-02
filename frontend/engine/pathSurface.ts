import type { Face } from "./sheet";
import { layer } from "./frameBuffers";
import { program } from "./motion/gl";

// Positions, colors and draw order come from the exact same Go sheet as
// Canvas and SVG. The shader only expands the pen in *local* coordinates
// before applying the complete affine transform, including reflections.
const vertex = `#version 300 es
layout(location=0) in vec2 corner;
layout(location=1) in vec2 a;
layout(location=2) in vec2 b;
uniform vec4 view;
uniform vec4 axes;
uniform vec3 pen;
uniform vec3 line;
out vec2 local;
flat out vec3 ends;
void main() {
  vec2 p=corner;
  if(pen.z>0.) {
    vec2 d=b-a;
    float len=length(d);
    local=corner*(pen.z+line.x);
    if(corner.x>0.) local.x+=len;
    ends=vec3(len,float(gl_InstanceID==0),float(gl_InstanceID==int(line.z)));
    p=a+(d*local.x+vec2(-d.y,d.x)*local.y)/len;
  }
  vec2 pos=axes.xy*p.x+axes.zw*p.y+pen.xy;
  gl_Position=vec4(pos*view.xy+view.zw,0.,1.);
}`;
const fragment = `#version 300 es
precision highp float;
uniform vec4 tint;
uniform vec3 pen;
uniform vec3 line;
in vec2 local;
flat in vec3 ends;
out vec4 shade;
void main() {
  if(pen.z==0.) {
    gl_FragDepth=0.;
    shade=tint;
    return;
  }
  // Distance in local pen space, with a one-device-pixel filter.
  // Join ends are round, exposed ends are cut at the endpoint.
  vec2 v=vec2(min(local.x,0.)*(1.-ends.y)+max(local.x-ends.x,0.)*(1.-ends.z),local.y);
  float r=length(v);
  vec2 n=r>0.00001?v/r:vec2(0.,1.);
  vec2 dx=dFdx(local),dy=dFdy(local);
  float w=length(vec2(dot(dx,n),dot(dy,n)));
  float a=clamp(.5+(pen.z-r)/w,0.,1.)-clamp(.5-(pen.z+r)/w,0.,1.);
  float cap=length(vec2(dx.x,dy.x));
  if(ends.y>0.) a*=clamp(.5+local.x/cap,0.,1.);
  if(ends.z>0.) a*=clamp(.5+(ends.x-local.x)/cap,0.,1.);
  if(a<=0.) discard;
  gl_FragDepth=(line.y+.5*a)/128.;
  shade=tint*a;
}`;

const hex = /^#(?:[0-9a-f]{6}|[0-9a-f]{8})$/i;
const empty = (c?: string) => !c || c === "transparent";

// A single, contiguous paint run. Mixed fills and strokes never cross
// a DOM item. Grow in blocks and move the cropped surface independently
// of its size, so a pan doesn't reallocate the drawing buffer every frame.
export class PathSurface {
  private readonly view;
  private readonly axes;
  private readonly pen;
  private readonly tint;
  private readonly shader;
  private readonly mesh;
  private readonly order;
  private readonly data;
  private readonly points;
  private readonly strips;
  private readonly line;
  private readonly pad = new Float32Array(128);
  private readonly cost: number;
  private readonly limit;
  private readonly colors = new Uint32Array(128);
  private readonly offsets = new Uint32Array(128);
  private readonly counts = new Int32Array(128);
  private origin = "";
  private constructor(
    private canvas: HTMLCanvasElement,
    private g: WebGL2RenderingContext,
    private lost: () => void,
    readonly fills: boolean,
  ) {
    if (
      (fills && g.getParameter(g.SAMPLES) !== 4) ||
      g.getParameter(g.DEPTH_BITS) < 16 ||
      g.getParameter(g.STENCIL_BITS) < 8
    )
      throw Error("GL_SAMPLES");
    this.limit = Math.min(8192, g.getParameter(g.MAX_RENDERBUFFER_SIZE));
    this.cost = fills ? 4 : 2;
    const p = (this.shader = program(g, vertex, fragment));
    g.useProgram(p);
    this.view = g.getUniformLocation(p, "view");
    this.axes = g.getUniformLocation(p, "axes");
    this.pen = g.getUniformLocation(p, "pen");
    this.line = g.getUniformLocation(p, "line");
    this.tint = g.getUniformLocation(p, "tint");
    this.data = g.createBuffer();
    this.mesh = g.createBuffer();
    this.strips = g.createVertexArray();
    this.points = g.createVertexArray();
    if (!this.data || !this.mesh || !this.strips || !this.points)
      throw Error("GL_ALLOC");
    g.bindVertexArray(this.strips);
    g.bindBuffer(g.ARRAY_BUFFER, this.mesh);
    g.bufferData(
      g.ARRAY_BUFFER,
      new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1]),
      g.STATIC_DRAW,
    );
    g.vertexAttribPointer(0, 2, g.FLOAT, false, 0, 0);
    g.enableVertexAttribArray(0);
    g.bindBuffer(g.ARRAY_BUFFER, this.data);
    for (const i of [1, 2]) {
      g.enableVertexAttribArray(i);
      g.vertexAttribDivisor(i, 1);
    }
    g.bindVertexArray(this.points);
    // Alternating ends of a contour limits overdraw on long ribbons.
    // The signed winding test below handles folds and overlaps.
    this.order = g.createBuffer();
    if (!this.order) throw Error("GL_ALLOC");
    const order = new Uint8Array(fills ? 256 * 128 : 0);
    for (let n = 3; fills && n <= 255; n++) {
      let at = (n * (n - 1)) / 2;
      for (let i = 0; i < n; i++)
        order[at++] = i % 2 === 0 ? i >> 1 : n - 1 - (i >> 1);
    }
    g.bindBuffer(g.ELEMENT_ARRAY_BUFFER, this.order);
    if (fills) g.bufferData(g.ELEMENT_ARRAY_BUFFER, order, g.STATIC_DRAW);
    g.enableVertexAttribArray(0);
    g.enable(g.BLEND);
    g.blendFunc(g.ONE, g.ONE_MINUS_SRC_ALPHA);
    g.enable(g.STENCIL_TEST);
    g.clearColor(0, 0, 0, 0);
    g.clearStencil(0);
    g.clearDepth(0);
    if (g.getError() !== g.NO_ERROR) throw Error("GL_INIT");
    canvas.addEventListener("webglcontextlost", lost);
  }
  static create(lost: () => void, fills: boolean, force: boolean) {
    const c = layer("sheet-layer");
    c.width = c.height = 1;
    Object.assign(c.style, {
      width: "auto",
      height: "auto",
      inset: "auto",
      top: "0",
      left: "0",
      transformOrigin: "0 0",
    });
    let gl: WebGL2RenderingContext | null = null;
    try {
      gl = c.getContext("webgl2", {
        alpha: true,
        antialias: fills,
        depth: true,
        stencil: true,
        premultipliedAlpha: true,
        preserveDrawingBuffer: false,
        failIfMajorPerformanceCaveat: !force,
      });
      if (!gl) return null;
      // Software GL can still be accepted despite failIfMajorPerformanceCaveat.
      // Keep only this local decision. No renderer string is retained or sent.
      if (!force) {
        const info = gl.getExtension("WEBGL_debug_renderer_info");
        const renderer = gl.getParameter(
          info?.UNMASKED_RENDERER_WEBGL ?? gl.RENDERER,
        );
        if (
          /SwiftShader|llvmpipe|softpipe|software rasterizer|Microsoft Basic Render|\bWARP\b/i.test(
            renderer,
          )
        ) {
          gl.getExtension("WEBGL_lose_context")?.loseContext();
          return null;
        }
      }
      return new PathSurface(c, gl, lost, fills);
    } catch {
      gl?.getExtension("WEBGL_lose_context")?.loseContext();
      return null;
    }
  }
  get pixels() {
    return this.canvas.width > 1
      ? this.canvas.width * this.canvas.height * this.cost
      : 0;
  }
  get visible() {
    return !!this.canvas.parentNode;
  }
  // A sheet can start with just a few small objects. Keep the reserved
  // surface detached until its large run actually appears.
  hide() {
    this.canvas.remove();
  }
  release() {
    const c = this.canvas;
    if (!c.parentNode && c.width === 1 && c.height === 1) return;
    c.remove();
    c.width = c.height = 1;
    this.origin = "";
  }
  dispose() {
    const g = this.g;
    this.canvas.removeEventListener("webglcontextlost", this.lost);
    this.release();
    if (g.isContextLost()) return;
    g.deleteVertexArray(this.points);
    g.deleteVertexArray(this.strips);
    g.deleteBuffer(this.data);
    g.deleteBuffer(this.mesh);
    g.deleteBuffer(this.order);
    g.deleteProgram(this.shader);
    g.getExtension("WEBGL_lose_context")?.loseContext();
  }
  reserve(w: number, h: number, spanX: number, spanY: number, pixels: number) {
    if (this.visible) return;
    const c = this.canvas;
    const block = (span: number, extent: number) =>
      span * 1.55 >= extent
        ? extent
        : Math.min(extent, Math.ceil((span * 1.15 + 24) / 256) * 256);
    const width = block(spanX, w),
      height = block(spanY, h);
    if (
      width <= 0 ||
      height <= 0 ||
      width > this.limit ||
      height > this.limit ||
      this.cost * width * height > pixels
    )
      return;
    if (c.width !== width) c.width = width;
    if (c.height !== height) c.height = height;
    this.origin = "";
    // Resolve lazy driver allocation during the idle callback.
    const g = this.g;
    g.clear(g.COLOR_BUFFER_BIT | g.STENCIL_BUFFER_BIT | g.DEPTH_BUFFER_BIT);
    this.checkSize(width, height);
    if (g.getError() !== g.NO_ERROR) throw Error("GL_ALLOC");
  }
  private checkSize(width: number, height: number) {
    if (
      this.g.drawingBufferWidth !== width ||
      this.g.drawingBufferHeight !== height
    )
      throw Error("GL_SIZE");
  }
  private resize(
    w: number,
    h: number,
    sx: number,
    sy: number,
    left: number,
    top: number,
    right: number,
    bottom: number,
    pixels: number,
  ) {
    const c = this.canvas;
    if (right <= left || bottom <= top) return false;
    // Do not shrink and reallocate during the same cue. A conservative
    // jump to the viewport is cheaper than repeated incremental resizes.
    const size = (old: number, span: number, extent: number) =>
      old <= extent && old >= span
        ? old
        : old > 1
          ? extent
          : Math.min(extent, Math.ceil((span * 1.25 + 32) / 512) * 512);
    const width = size(c.width, right - left, w),
      height = size(c.height, bottom - top, h);
    // Charge a color and a packed depth/stencil surface for lines, or
    // four color samples for fills. Drivers can allocate extra buffers.
    if (!(
      width > 0 &&
      height > 0 &&
      width <= this.limit &&
      height <= this.limit &&
      this.cost * width * height <= pixels
    ))
      return false;
    const x = Math.max(
      0,
      Math.min(w - width, Math.round((left + right - width) / 2)),
    );
    const y = Math.max(
      0,
      Math.min(h - height, Math.round((top + bottom - height) / 2)),
    );
    const g = this.g;
    if (c.width !== width || c.height !== height) {
      if (c.width !== width) c.width = width;
      if (c.height !== height) c.height = height;
      this.checkSize(width, height);
    }
    const key = [x, y, sx, sy, width, height].join("/");
    if (this.origin !== key) {
      this.origin = key;
      c.style.transform =
        "matrix(" + [1 / sx, 0, 0, 1 / sy, x / sx, y / sy].join(",") + ")";
      g.viewport(0, 0, width, height);
      g.uniform4f(
        this.view,
        (2 * sx) / width,
        (-2 * sy) / height,
        -1 - (2 * x) / width,
        1 + (2 * y) / height,
      );
    }
    return true;
  }
  draw(
    stage: HTMLElement,
    d: Float32Array,
    faces: Face[],
    colors: string[],
    w: number,
    h: number,
    sx: number,
    sy: number,
    pixels: number,
  ) {
    let left = w,
      top = h,
      right = 0,
      bottom = 0,
      n = 0;
    // Validate the entire run before painting. Unsupported paint or
    // geometry goes to the existing SVG/Canvas path at this same time.
    for (let i = 0; i < d.length;) {
      const f = faces[d[i]],
        ops = d[i + 14],
        j = i + 15;
      if (
        !f ||
        f.ink ||
        n >= 128 ||
        d[i + 1] !== d[1] + n ||
        ops < 2 ||
        d[j] !== 0
      )
        return 0;
      const fill = d[i + 11] ? colors[d[i + 11] - 1] : f.fill;
      const stroke = d[i + 12] ? colors[d[i + 12] - 1] : f.stroke;
      const line = f.open;
      const color = line ? stroke : fill;
      if (!color || !hex.test(color)) return 0;
      if (line) {
        if (!empty(fill) || !f.width || f.width <= 0) return 0;
      } else {
        // Every triangle contributes at most one unit to the winding.
        if (!empty(stroke) || ops < 4 || ops > 256) return 0;
        if (!this.fills) return 0;
      }
      const a = d[i + 3],
        b = d[i + 4],
        c = d[i + 5],
        e = d[i + 6],
        tx = d[i + 7],
        ty = d[i + 8];
      const radius = line ? f.width! * 0.5 : 0;
      const rx = radius * Math.hypot(a, c) * sx,
        ry = radius * Math.hypot(b, e) * sy;
      if (line) {
        // Upper bound on the size of a device pixel in local pen space.
        const inv =
          Math.hypot(a * sx, b * sy, c * sx, e * sy) /
          (Math.abs(a * e - b * c) * sx * sy);
        if (!Number.isFinite(inv) || inv > 256 || Math.hypot(rx, ry) > 32)
          return 0;
        this.pad[n] = inv;
      }
      const count = line ? ops : ops - 1;
      const end = j + count * 3;
      if (end > d.length || (!line && d[end] !== 4)) return 0;
      for (let k = j; k < end; k += 3) {
        if (k !== j && d[k] !== 1) return 0;
        const u = d[k + 1],
          v = d[k + 2];
        if (line && k !== j && u === d[k - 2] && v === d[k - 1]) return 0;
        const x = (a * u + c * v + tx) * sx,
          y = (b * u + e * v + ty) * sy;
        left = Math.min(left, x - rx);
        top = Math.min(top, y - ry);
        right = Math.max(right, x + rx);
        bottom = Math.max(bottom, y + ry);
      }
      this.offsets[n] = i;
      this.counts[n] = line ? count : -count;
      const value = parseInt(color.slice(1), 16);
      this.colors[n] = color.length === 7 ? (value << 8) | 255 : value;
      n++;
      i = end + (line ? 0 : 1);
    }
    if (
      !this.resize(
        w,
        h,
        sx,
        sy,
        Math.max(0, Math.floor(left) - 2),
        Math.max(0, Math.floor(top) - 2),
        Math.min(w, Math.ceil(right) + 2),
        Math.min(h, Math.ceil(bottom) + 2),
        pixels,
      )
    )
      return 0;
    const g = this.g;
    g.clear(g.COLOR_BUFFER_BIT | g.STENCIL_BUFFER_BIT | g.DEPTH_BUFFER_BIT);
    g.bufferData(g.ARRAY_BUFFER, d, g.STREAM_DRAW);
    for (let k = 0; k < n; k++) {
      const i = this.offsets[k],
        count = this.counts[k],
        v = (i + 16) * 4;
      const color = this.colors[k];
      const alpha = ((color & 255) / 255) * Math.min(1, Math.max(0, d[i + 2]));
      if (!alpha) continue;
      g.uniform4f(this.axes, d[i + 3], d[i + 4], d[i + 5], d[i + 6]);
      g.uniform3f(
        this.pen,
        d[i + 7],
        d[i + 8],
        count > 0 ? faces[d[i]].width! * 0.5 : 0,
      );
      g.uniform4f(
        this.tint,
        ((color >>> 24) * alpha) / 255,
        (((color >>> 16) & 255) * alpha) / 255,
        (((color >>> 8) & 255) * alpha) / 255,
        alpha,
      );
      if (count > 0) {
        g.bindVertexArray(this.strips);
        g.vertexAttribPointer(1, 2, g.FLOAT, false, 12, v);
        g.vertexAttribPointer(2, 2, g.FLOAT, false, 12, v + 12);
        // Take the maximum coverage of each stroke in its own depth
        // interval. Stencil resolves ties exactly once, so translucent
        // self-intersections don't darken. The next stroke has a strictly
        // higher interval and blends normally in document order.
        g.uniform3f(this.line, this.pad[k], k, count - 2);
        g.enable(g.DEPTH_TEST);
        g.depthFunc(g.GREATER);
        g.stencilFunc(g.ALWAYS, 1, 255);
        g.stencilOp(g.KEEP, g.KEEP, g.REPLACE);
        g.colorMask(false, false, false, false);
        g.drawArraysInstanced(g.TRIANGLE_STRIP, 0, 4, count - 1);
        g.depthFunc(g.EQUAL);
      } else {
        g.disable(g.DEPTH_TEST);
        // Signed strip area implements Canvas' nonzero fill rule, even
        // for concave or self-crossing contours. No CPU triangulation.
        g.bindVertexArray(this.points);
        g.vertexAttribPointer(0, 2, g.FLOAT, false, 12, v);
        g.colorMask(false, false, false, false);
        g.stencilFunc(g.ALWAYS, 0, 255);
        g.stencilOpSeparate(g.FRONT, g.KEEP, g.KEEP, g.INCR_WRAP);
        g.stencilOpSeparate(g.BACK, g.KEEP, g.KEEP, g.DECR_WRAP);
        g.drawElements(
          g.TRIANGLE_STRIP,
          -count,
          g.UNSIGNED_BYTE,
          (count * (count + 1)) / 2,
        );
      }
      g.colorMask(true, true, true, true);
      g.stencilFunc(g.NOTEQUAL, 0, 255);
      g.stencilOp(g.KEEP, g.KEEP, g.ZERO);
      if (count > 0) g.drawArraysInstanced(g.TRIANGLE_STRIP, 0, 4, count - 1);
      else
        g.drawElements(
          g.TRIANGLE_STRIP,
          -count,
          g.UNSIGNED_BYTE,
          (count * (count + 1)) / 2,
        );
    }
    if (g.isContextLost()) throw Error("GL_LOST");
    const c = this.canvas;
    c.style.zIndex = String(d[1]);
    if (c.parentNode !== stage) stage.append(c);
    return this.pixels;
  }
}
