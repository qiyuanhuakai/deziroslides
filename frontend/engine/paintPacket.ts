import type { BrowserFrame, Paint } from "./browser";
import type { FrameIR, PaintNode } from "./frameIR";
import type { Point, Box } from "./plan";
import type { ShapeGeometry } from "./shapeGeometry";

export type Projection = {
  alpha: number;
  box: Box;
  corners: Point[];
  offset: Point;
  outline?: ShapeGeometry;
  transform?: number[];
  back: boolean;
  depth: number;
};

// The Go camera already projected each corner including offsets. CSS and
// Office read the same homography in column-major and affine form respectively.
export function matrix(m: number[]) {
  if (!m[6] && !m[7]) return "matrix(" + m.slice(0, 6).join(",") + ")";
  return (
    "matrix3d(" +
    [
      m[0],
      m[1],
      0,
      m[6],
      m[2],
      m[3],
      0,
      m[7],
      0,
      0,
      1,
      0,
      m[4],
      m[5],
      0,
      1,
    ].join(",") +
    ")"
  );
}
export function projection(n: Paint): Projection {
  return {
    box: n.box,
    alpha: n.alpha,
    back: !!n.back,
    depth: n.depth ?? 0,
    transform: n.transform,
    corners: n.corners!,
    offset: [0, 0] as Point,
    outline: n.outline,
  };
}

export function capture(
  frame: BrowserFrame,
  width: number,
  height: number,
): FrameIR {
  const packet = frame.packet;
  const issues: string[] = [];
  const nodes: PaintNode[] = packet.nodes.map((n) => {
    const o = frame.state.elements[n.id];
    const common = {
      id: n.id,
      kind: o["x-kind"] ?? o.type,
      source: n.source,
      parents: n.parents,
      name: o["x-name"] || o["x-role"],
      alt: o["x-alt"],
      z: n.z,
      alpha: n.alpha,
      box: n.box,
    };
    if (n.wire) {
      const w = n.wire;
      return {
        ...common,
        from: o.from,
        to: o.to,
        anchor: o["x-anchor"],
        text: o.label,
        style: { ...o.style, strokeWidth: w.width },
        path: w.path,
        arrow: w.arrow,
        draw: w.draw,
        route: w.route,
        arrowStart: w.arrowStart,
      };
    }
    if (n.back) issues.push("BACK_FACE:" + n.id);
    if (n.spawn) issues.push("TEXT_ANCHOR:" + n.id);
    return {
      ...common,
      crop: !!o["x-crop"],
      mask: o["x-mask"],
      style: o.style,
      transform: n.transform,
      quad: n.corners,
      width: o.w || 1,
      height: o.h || 1,
      back: !!n.back,
      shape: o.shape,
      geometry: n.outline,
      text: n.text ?? (n.back ? o.backContent : (o.content ?? o.text)),
      layer: o["x-layerId"],
      asset: o["x-assetId"],
      fit: o["x-fit"],
    };
  });
  return {
    version: 1,
    scene: packet.scene,
    step: packet.step,
    time: packet.time,
    background: packet.background,
    width,
    height,
    nodes,
    issues,
    misses: packet.misses,
    camera: !!packet.camera,
  };
}
