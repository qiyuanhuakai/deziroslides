// Types for the compiled document and snapshots emitted by the Go player.
// This module deliberately has no executable code.
import type { MotionFrame } from "./motion/types";
import type { Stop } from "./protocol";

export type Obj = Record<string, any>;
export type ElementData = Obj & {
  id: string;
  type: "text" | "shape" | "edge" | "group";
};
export type State = {
  camera: Obj;
  elements: Record<string, ElementData>;
  order: string[];
};
export type Track = {
  id: string;
  action: string;
  temp?: boolean;
  opId?: string;
  start: number;
  end: number;
  patch?: Obj;
  anim?: Obj;
};
export type Transition = {
  matches?: { from: string; to: string; disabled?: boolean }[];
  type: string;
  direction?: string;
  base: State;
};
export type Timeline = {
  span?: Timeline[];
  holdMs?: number;
  window?: { ahead: number; offset: number; total: number };
  motion?: import("./motion/types").MotionTrack[];
  enter?: boolean;
  durationMs: number;
  tracks: Track[];
  transition?: Transition;
};
export type Plan = {
  base: State;
  document: {
    meta: Obj;
    steps: {
      id: string;
      title?: string;
      note?: string;
      advanceMs?: number;
      ops: Obj[];
    }[];
  };
  steps: Timeline[];
  stops?: Stop[];
};
export type Snapshot = { S: State; P: State };
export type Effects = {
  scale?: number;
  alpha?: number;
  dx?: number;
  dy?: number;
  labelOffset?: { x: number; y: number };
  controlOffset?: { x: number; y: number };
  draw?: number;
  spawn?: Track;
  progress?: number;
};
export type Mix = {
  misses?: [string, string][];
  mode?: string;
  width?: number;
  height?: number;
  from: State;
  to: State;
  sourceFrame?: Frame;
  targetFrame?: Frame;
  prev: Map<string, string>;
  pairs: Map<string, string>;
  ratio: number;
  dx: number;
  dy: number;
};
export type Frame = {
  constrained?: boolean;
  motion?: Map<string, MotionFrame[]>;
  layout?: MotionFrame;
  timeMs?: number;
  clock?: Record<string, number>;
  state: State;
  fx: Map<string, Effects>;
  mix?: Mix;
  background?: string;
  spatial?: Obj;
  layers?: Record<string, boolean>;
  continuous?: boolean;
  quality?: number;
  parallax?: [number, number];
  viewportScale?: number;
};

export type Box = [number, number, number, number];
export type Point = [number, number];

export type SimulationInput = {
  variableId: string;
  atMs: number;
  value: number;
};
export type SimulationTrack = { simulationInputs?: SimulationInput[] };

export type Mode =
  "single" | "pair" | "four" | "overview" | "focus" | "summary" | "row";
export type Position = { step: number; ms: number; missing?: boolean };
export type ViewPose = {
  viewport?: import("./wheel").ZoomView;
  camera?: Obj;
  fan?: number;
  effects?: Obj[];
};
export type Column = SimulationTrack &
  Position &
  ViewPose & { sceneId: string; vars: Obj; layers: Obj };
export type Comparison = {
  override?: boolean;
  sync?: { stage: boolean; time: boolean; highlight: boolean };
  mode: Mode;
  stageId: string;
  progress: number;
  linked: boolean;
  active: string[];
  columns: Record<string, Column>;
  followMs?: number;
  beforeSolo?: {
    override?: boolean;
    mode: Mode;
    active: string[];
    linked: boolean;
    followMs?: number;
    status?: string;
    columns: Record<string, Column>;
  };
};

export type Location = SimulationTrack &
  Comparison &
  ViewPose & {
    sceneId: string;
    // The shared playback clock can drive a focused column while its
    // containing slide stays on the exact frame where focus began.
    soloClock?: {
      viewId: string;
      parent: Pick<
        ClockFrame,
        "status" | "direction" | "durationMs" | "positionMs"
      >;
    };
    step: number;
    vars: Obj;
    layers: Obj;
    selected: string[];
    selectedScene?: string;
    selectedView?: string;
    highlights: Obj[];
    tracking: boolean;
    unmatched?: boolean;
  };
type ClockFrame = {
  stepId: string | null;
  durationMs: number;
  positionMs: number;
  direction: string;
  status: string;
  strokes: Obj[];
  view: Obj;
  clipId: string;
  clipPlaying: boolean;
  clipMs: number;
};
type ReturnFrame = ClockFrame & {
  local: Location;
  index: number;
  route?: boolean;
};
export type Exploration = {
  serial: number;
  index: number;
  stack: ReturnFrame[];
  local: Location;
  shared: Obj;
  sharedTrack?: Obj[];
  problem?: string;
  undoDepth: number;
};
type Moment = ClockFrame & { explore: Exploration };
export type JourneyUpdate = { data: Moment; exit?: boolean };
