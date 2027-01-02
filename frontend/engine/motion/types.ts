import catalog from "../../../schema/motion.schema.json" with { type: "json" };
import type { Obj } from "../plan";
export const actions = catalog["x-catalog"];
export const properties = catalog["x-properties"];
export type Property = keyof typeof properties;
export type PropertyValue = number | boolean | string | Record<string, number>;
export type PropertyKeyframe = {
  t: number;
  value: PropertyValue;
  ease?: string;
  bezier?: number[];
  stiffness?: number;
  damping?: number;
  inertia?: number;
};
export const styles = catalog["x-styles"];
export type Kind = keyof typeof actions;
export type Style = keyof typeof styles;
export type MotionPoint = {
  x: number;
  y: number;
  z?: number;
  w?: number;
  h?: number;
  t?: number;
  zoom?: number;
  roll?: number;
  tiltX?: number;
  tiltY?: number;
  perspective?: number;
};
export type MotionAction = Obj & {
  id: string;
  version: 1;
  kind: Kind;
  targets: string[];
  to?: string | string[];
  trigger?: "click" | "with" | "after" | "enter";
  at?: number | string;
  style?: Style;
  durationMs?: number;
  staggerMs?: number;
  delayMs?: number;
  ease?: string;
  locked?: boolean;
  muted?: boolean;
  solo?: boolean;
  relativePath?: boolean;
  dataOrder?: string[];
  path?: MotionPoint[];
  lookPath?: MotionPoint[];
  property?: Property;
  keys?: PropertyKeyframe[];
  blend?: "add" | "replace";
  rect?: MotionPoint;
  camera?: MotionPoint;
};
export type MotionTrack = { start: number; end: number; spec: MotionAction };
export type Cue = MotionTrack & { index: number };
export type MotionStep = {
  id: string;
  actions: MotionAction[];
  title?: string;
  enter?: boolean;
  minDurationMs?: number;
};
// Resolved by engine.ResolveTrace. Every adapter uses local slide units.
export type TraceStroke = {
  contour?: boolean;
  progress: number;
  width: number;
  color: string;
  cap: CanvasLineCap;
  join: CanvasLineJoin;
};
export type MotionFrame = {
  ink?: TraceStroke;
  a: MotionAction;
  raw: number;
  r: number;
  t: number;
  duration: number;
  active: boolean;
  past: boolean;
  future: boolean;
};
export const list = (v?: string | string[]): string[] =>
  !v ? [] : Array.isArray(v) ? v : [v];
export const clamp = (x: number, min = 0, max = 1) =>
  Math.max(min, Math.min(max, x));
export const mix = (a: number, b: number, t: number) => a + (b - a) * t;
export const ease5 = (r: number) => r * r * r * (10 - 15 * r + 6 * r * r);
