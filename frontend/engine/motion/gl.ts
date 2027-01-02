// Only these application-owned shaders can run. Each instance represents a
// capsule, including zero-length capsules for particles. The CPU and GPU take
// the same batch of positions in logical slide space and premultiply at draw.
const capsules = `#version 300 es
layout(location=0) in vec4 endpoints;
layout(location=1) in float diameter;
layout(location=2) in vec4 rgba;
uniform vec2 extent;
out vec4 tint;
out vec2 local;
out vec2 limits;
void main() {
  vec2 a=endpoints.xy,b=endpoints.zw;
  vec2 dir=b-a;
  float len=length(dir),r=diameter*.5;
  dir=len>0.00001?dir/len:vec2(1.,0.);
  float x=(gl_VertexID&1)==0?-r-1.:len+r+1.;
  float y=gl_VertexID<2?-r-1.:r+1.;
  vec2 p=a+dir*x+vec2(-dir.y,dir.x)*y;
  local=vec2(x,y);
  limits=vec2(len,r);
  gl_Position=vec4((p/extent*2.-1.)*vec2(1.,-1.),0.,1.);
  tint=rgba;
}`;
const ink = `#version 300 es
precision highp float;
in vec4 tint;
in vec2 local;
in vec2 limits;
out vec4 shade;
void main() {
  float d=length(vec2(local.x-clamp(local.x,0.,limits.x),local.y));
  float a=tint.a*(1.-smoothstep(limits.y-.6,limits.y+.6,d));
  shade=vec4(tint.rgb*a,a);
}`;
const screen = `#version 300 es
out vec2 uv;
void main(){
  uv=vec2((gl_VertexID<<1)&2,gl_VertexID&2);
  gl_Position=vec4(uv*2.-1.,0.,1.);
}`;
const blur = `#version 300 es
precision highp float;
in vec2 uv;
uniform sampler2D src;
uniform vec2 offsetUV;
out vec4 shade;
void main(){
  // Linear sampling combines the inner and outer pairs of a Gaussian kernel.
  vec2 a=offsetUV*1.38461538,b=offsetUV*3.23076923;
  shade=texture(src,uv)*.22702703
        +(texture(src,uv-a)+texture(src,uv+a))*.31621622
        +(texture(src,uv-b)+texture(src,uv+b))*.07027027;
}`;
export function program(
  g: WebGL2RenderingContext,
  vertex: string,
  fragment: string,
) {
  const p = g.createProgram();
  if (!p) throw Error("GL_ALLOC");
  for (const [type, text] of [
    [g.VERTEX_SHADER, vertex],
    [g.FRAGMENT_SHADER, fragment],
  ] as const) {
    const shader = g.createShader(type);
    if (!shader) throw Error("GL_ALLOC");
    g.shaderSource(shader, text);
    g.compileShader(shader);
    if (!g.getShaderParameter(shader, g.COMPILE_STATUS)) {
      g.deleteShader(shader);
      g.deleteProgram(p);
      throw Error("GL_SHADER");
    }
    g.attachShader(p, shader);
    g.deleteShader(shader);
  }
  g.linkProgram(p);
  if (!g.getProgramParameter(p, g.LINK_STATUS)) {
    g.deleteProgram(p);
    throw Error("GL_LINK");
  }
  return p;
}
export class AcceleratedEffects {
  private draw: WebGLProgram;
  private blur: WebGLProgram;
  private buffer: WebGLBuffer;
  private geometry: WebGLVertexArrayObject;
  private textures: WebGLTexture[] = [];
  private targets: WebGLFramebuffer[] = [];
  private extent: WebGLUniformLocation | null;
  private offset: WebGLUniformLocation | null;
  private size = "";
  constructor(private g: WebGL2RenderingContext) {
    this.draw = program(g, capsules, ink);
    this.blur = program(g, screen, blur);
    this.extent = g.getUniformLocation(this.draw, "extent");
    this.offset = g.getUniformLocation(this.blur, "offsetUV");
    this.buffer = g.createBuffer()!;
    this.geometry = g.createVertexArray()!;
    if (!this.buffer || !this.geometry) throw Error("GL_ALLOC");
    g.bindVertexArray(this.geometry);
    g.bindBuffer(g.ARRAY_BUFFER, this.buffer);
    for (const [id, n, start] of [
      [0, 4, 0],
      [1, 1, 4],
      [2, 4, 5],
    ]) {
      g.vertexAttribPointer(id, n, g.FLOAT, false, 36, start * 4);
      g.enableVertexAttribArray(id);
      g.vertexAttribDivisor(id, 1);
    }
    g.bindVertexArray(null);
    g.enable(g.BLEND);
    g.blendFunc(g.ONE, g.ONE_MINUS_SRC_ALPHA);
    g.clearColor(0, 0, 0, 0);
  }
  private resize(w: number, h: number) {
    if (this.size === w + "x" + h) return;
    const g = this.g;
    for (let i = 0; i < 3; i++) {
      const tex = this.textures[i] ?? (this.textures[i] = g.createTexture()!);
      const target =
        this.targets[i] ?? (this.targets[i] = g.createFramebuffer()!);
      if (!tex || !target) throw Error("GL_ALLOC");
      g.bindTexture(g.TEXTURE_2D, tex);
      g.texParameteri(g.TEXTURE_2D, g.TEXTURE_MIN_FILTER, g.LINEAR);
      g.texParameteri(g.TEXTURE_2D, g.TEXTURE_MAG_FILTER, g.LINEAR);
      g.texParameteri(g.TEXTURE_2D, g.TEXTURE_WRAP_S, g.CLAMP_TO_EDGE);
      g.texParameteri(g.TEXTURE_2D, g.TEXTURE_WRAP_T, g.CLAMP_TO_EDGE);
      g.texImage2D(
        g.TEXTURE_2D,
        0,
        g.RGBA,
        i === 2 ? w : Math.ceil(w / 2),
        i === 2 ? h : Math.ceil(h / 2),
        0,
        g.RGBA,
        g.UNSIGNED_BYTE,
        null,
      );
      g.bindFramebuffer(g.FRAMEBUFFER, target);
      g.framebufferTexture2D(
        g.FRAMEBUFFER,
        g.COLOR_ATTACHMENT0,
        g.TEXTURE_2D,
        tex,
        0,
      );
      if (g.checkFramebufferStatus(g.FRAMEBUFFER) !== g.FRAMEBUFFER_COMPLETE)
        throw Error("GL_TARGET");
    }
    this.size = w + "x" + h;
  }
  paint(
    batch: Float32Array,
    n: number,
    width: number,
    height: number,
    glow: number,
    w: number,
    h: number,
  ) {
    const g = this.g;
    if (g.isContextLost()) throw Error("GL_LOST");
    this.resize(w, h);
    if (!w || !h) throw Error("GL_ALLOC");
    const dots = () => {
      g.useProgram(this.draw);
      g.uniform2f(this.extent, width, height);
      g.bindVertexArray(this.geometry);
      g.drawArraysInstanced(g.TRIANGLE_STRIP, 0, 4, n);
      g.bindVertexArray(null);
    };
    g.bindBuffer(g.ARRAY_BUFFER, this.buffer);
    g.bufferData(g.ARRAY_BUFFER, batch, g.STREAM_DRAW, 0, 9 * n);
    g.bindFramebuffer(g.FRAMEBUFFER, this.targets[2]);
    g.viewport(0, 0, w, h);
    g.clear(g.COLOR_BUFFER_BIT);
    if (glow > 0) {
      const x = Math.ceil(w / 2),
        y = Math.ceil(h / 2);
      g.bindFramebuffer(g.FRAMEBUFFER, this.targets[0]);
      g.viewport(0, 0, x, y);
      g.clear(g.COLOR_BUFFER_BIT);
      dots();
      g.useProgram(this.blur);
      g.bindFramebuffer(g.FRAMEBUFFER, this.targets[1]);
      g.clear(g.COLOR_BUFFER_BIT);
      g.bindTexture(g.TEXTURE_2D, this.textures[0]);
      g.uniform2f(this.offset, glow / width, 0);
      g.drawArrays(g.TRIANGLES, 0, 3);
      g.bindFramebuffer(g.FRAMEBUFFER, this.targets[2]);
      g.viewport(0, 0, w, h);
      g.bindTexture(g.TEXTURE_2D, this.textures[1]);
      g.uniform2f(this.offset, 0, glow / height);
      g.drawArrays(g.TRIANGLES, 0, 3);
    }
    dots();
    // The default framebuffer still shows the previous complete batch. Only
    // resize and blit once the glow and all foreground instances are ready.
    const error = g.getError();
    if (error !== g.NO_ERROR)
      throw Error(error === g.OUT_OF_MEMORY ? "GL_MEMORY" : "GL_DRAW");
    const started = performance.now();
    const canvas = g.canvas;
    if (canvas.width !== w) canvas.width = w;
    if (canvas.height !== h) canvas.height = h;
    if (g.drawingBufferWidth !== w || g.drawingBufferHeight !== h)
      throw Error("GL_ALLOC");
    g.bindFramebuffer(g.READ_FRAMEBUFFER, this.targets[2]);
    g.bindFramebuffer(g.DRAW_FRAMEBUFFER, null);
    g.blitFramebuffer(0, 0, w, h, 0, 0, w, h, g.COLOR_BUFFER_BIT, g.NEAREST);
    if (g.isContextLost() || g.getError() !== g.NO_ERROR)
      throw Error("GL_COMMIT");
    return performance.now() - started;
  }
  destroy() {
    const g = this.g;
    g.deleteBuffer(this.buffer);
    g.deleteVertexArray(this.geometry);
    g.deleteProgram(this.draw);
    g.deleteProgram(this.blur);
    this.textures.forEach((t) => g.deleteTexture(t));
    this.targets.forEach((t) => g.deleteFramebuffer(t));
  }
}
