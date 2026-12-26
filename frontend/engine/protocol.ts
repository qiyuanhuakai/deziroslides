// Wire format shared by the self-contained player, its speaker window,
// and the trusted snapshot evaluator. The desktop has no JS UI bridge.
export interface CanvasTheme {
  background: string;
  surface: string;
  text: string;
  muted: string;
  accent: string;
  selected: string;
  border: string;
  radius: number;
  blur: number;
  tools?: Record<string, string>;
}

export type Point = number[];

export interface View {
  zoom: number;
  center: Point;
}

export interface Laser {
  x: number;
  y: number;
  active: boolean;
}

export interface Stroke {
  id: string;
  tool: string;
  points: Point[];
}

export interface Timer {
  mode: string;
  running: boolean;
  valueMs: number;
}

export interface Input {
  inputId: string;
  strokeId?: string;
  type: string;
  value?: number;
  point?: Point;
  tool?: string;
  clipId?: string;
  event?: Record<string, unknown>;
}

export interface Stop {
  key: string;
  slideId: string;
  sceneId: string;
  stepId: string;
  number: number;
  stepIndex: number;
  routeIndex: number;
  stepCount: number;
  section: string;
  title: string;
  background?: string;
}

export interface PresenterState {
  clockHold?: boolean;
  sessionId: string;
  revision: number;
  sequence: number;
  sentAt: number;
  stepId: string | null;
  direction: string;
  status: string;
  positionMs: number;
  durationMs: number;
  blackout: string;
  laser: Laser;
  strokes: Stroke[];
  view: View;
  timer: Timer;
  tool: string;
  clipId?: string;
  clipMs?: number;
  clipPlaying?: boolean;
  explore?: Record<string, unknown>;
  automatic?: boolean;
  rehearsing?: boolean;
  remainingMs?: number;
}
