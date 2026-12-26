import { subdeck, replay, cameraOverride } from "./replay";
import { Deck, type Obj } from "./plan";
import { stageFrame, makeFrame, SCENE_VERSION, type SceneIR } from "./frameIR";
import { localTimeline, type Exploration } from "./journey";
import { liveFrame } from "./live";

// Evaluates a single-pane Scene IR in Go's trusted JS VM. No page, clock,
// previous paint, CSS parser or user-defined program is required.
export function bind(raw: string) {
  const ir: SceneIR = JSON.parse(raw);
  if (ir.version !== SCENE_VERSION) throw Error("SCENE_VERSION");
  const main = new Deck(ir.plan);
  return (index: number, position: number, runtime?: string) => {
    const opts: Obj = runtime ? JSON.parse(runtime) : {};
    const root = opts.subplan ? subdeck(main, opts.subplan) : main;
    const state = opts.explore
      ? undefined
      : replay(root, index, position, opts);
    const x: Exploration | undefined = opts.explore ?? state?.explore;
    const nested = localTimeline(root.plan, x);
    const deck = nested ? subdeck(root, x!.local.sceneId) : root;
    const i = nested ? x!.local.step : (x?.index ?? index);
    const { width: w, height: h } = deck,
      issues: string[] = [];
    let sample = deck.sample(i, state?.positionMs ?? position);
    if (x) sample = liveFrame(root.plan, sample, x.local, x, issues, w, h);
    const camera = cameraOverride(root, index, opts, x?.local.sceneId);
    if (camera)
      sample.state = {
        ...sample.state,
        camera: { ...sample.state.camera, ...camera },
      };
    const { frame } = stageFrame(deck.plan, sample, i, false);
    const result = makeFrame(deck.plan, i, frame, w, h, undefined, issues);
    if (opts.preview)
      return JSON.stringify({
        ...result,
        preview: {
          camera: frame.state.camera,
          step_index: i,
          position_ms: state?.positionMs ?? position,
          scene_id: x?.local.sceneId ?? result.scene,
          highlights: x?.local.highlights,
          tracking: x?.local.tracking,
          interaction_sequence: x?.serial,
          stack: x?.stack.map((f) => f.local.sceneId),
        },
      });
    return JSON.stringify(result);
  };
}
