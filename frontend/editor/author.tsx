import { useEffect, useEffectEvent, useRef, useState } from "react";
import { call, on, error, type View, send } from "../bridge";
import { translate } from "../i18n";
import type { Obj } from "../engine/plan";
import { parseCells } from "../engine/data";
import { importImage, type Request, type ToolProps } from "./authoring";
import { Insert } from "./insert";
import { Deliver } from "./deliver";
import { TransitionPanel } from "./motion/transition";
import { MotionLibrary } from "./motion/gallery";
import { SpaceMap } from "./atlas";
import { Studio } from "./motion/studio";
import { StylePanel } from "./motion/looks";
import { Timeline } from "./timeline";
import { Recordings } from "./recordings";
import { Timings } from "./timings";
import { Space, spaceTools } from "./space";
import { Rules } from "./events";
import { Bindings } from "./bindings";
import { SceneLibrary } from "./children";
import { Simulation } from "./simulation";
import { Comparison, SemanticLinks } from "./comparison";
import { References } from "./references";
import { Design, designTools } from "./design";
import { Arrange, arrangeTools } from "./arrange";
import { Resources, Inspection } from "./resources";
import "./author.css";
import { SemanticTools, semanticTools } from "./semantic";

export function Author({ view }: { view: View }) {
  const [open, show] = useState<{ request: Request; doc: Obj }>();
  const count = useRef(0);
  const openTool = useEffectEvent(async (payload: Partial<Request>) => {
    if (payload.kind === "editGuide") {
      window.dispatchEvent(new Event("edit-guide"));
      return;
    }
    if (payload.kind === "paintReady") {
      error(translate(view.prefs.language)("paintReady"));
      return;
    }
    if (
      view.readOnly &&
      payload.kind !== "simulateEvents" &&
      payload.kind !== "pagePreview" &&
      payload.kind !== "inspect" &&
      payload.kind !== "visualEditor" &&
      payload.kind !== "deliver"
    )
      return;
    const token = ++count.current;
    const ids = payload.ids ?? view.selection ?? [];
    const request: Request = {
      kind: payload.kind!,
      scene: view.navigator!.scene,
      revision: view.revision,
      ...payload,
      ids,
    };
    if (request.kind === "image" && request.extra?.assets?.length > 1)
      request.kind = "figure";
    const doc = await call<Obj>("Authoring", request.scene, request.revision);
    if (count.current === token) show({ doc, request });
  });
  useEffect(() => {
    const open = (e: Event) => openTool((e as CustomEvent).detail).catch(error);
    window.addEventListener("open-tool", open);
    const off = on("author", (data) => openTool(data).catch(error));
    const paste = (e: ClipboardEvent) => {
      if (
        e.defaultPrevented ||
        !e.clipboardData ||
        (e.target as Element)?.closest?.(
          ".slide-list,.editor-dialog,input,textarea,[contenteditable=true]",
        ) ||
        document.querySelector(".editor-dialog[open],.inline")
      )
        return;
      const text = e.clipboardData.getData("text/plain");
      const images = Array.from(e.clipboardData.files).filter((file) =>
        file.type.startsWith("image/"),
      );
      if (text.startsWith("DeziroSlides:")) {
        e.preventDefault();
        send("paste");
        return;
      }
      if (text.includes("\t")) {
        e.preventDefault();
        try {
          openTool({
            kind: "table",
            extra: { cells: parseCells(text, "\t") },
          }).catch(error);
        } catch {
          error("CSV_QUOTE");
        }
        return;
      }
      if (images.length) {
        e.preventDefault();
        Promise.all(images.map(importImage))
          .then((assets) => openTool({ kind: "image", extra: { assets } }))
          .catch(error);
        return;
      }
      if (text && !text.startsWith("DeziroSlides/pages.v2:")) {
        e.preventDefault();
        openTool({ kind: "markdown", extra: { source: text } }).catch(error);
      }
    };
    window.addEventListener("paste", paste);
    return () => {
      window.removeEventListener("open-tool", open);
      window.removeEventListener("paste", paste);
      off?.();
    };
  }, []);
  if (!open) return null;
  const props: ToolProps = {
    ...open,
    view,
    t: translate(view.prefs.language),
    close: () => show(undefined),
  };
  if (
    ["motionEditor", "motionAdvanced", "motionArrange"].includes(
      open.request.kind,
    )
  )
    return <Studio key={count.current} {...props} />;
  if (["motionTransition", "changeTransition"].includes(open.request.kind))
    return <TransitionPanel key={count.current} {...props} />;
  if (semanticTools.includes(open.request.kind))
    return <SemanticTools key={count.current} {...props} />;
  if (open.request.kind === "motionLibrary")
    return <MotionLibrary key={count.current} {...props} />;
  if (open.request.kind === "spaceMap")
    return <SpaceMap key={count.current} {...props} />;
  if (open.request.kind === "motionStyle")
    return <StylePanel key={count.current} {...props} />;
  if (open.request.kind === "deliver")
    return <Deliver key={count.current} {...props} />;
  if (open.request.kind === "recordings")
    return <Recordings key={count.current} {...props} />;
  if (open.request.kind === "timings")
    return <Timings key={count.current} {...props} />;
  if (["timeEditor", "pagePreview"].includes(open.request.kind))
    return <Timeline key={count.current} {...props} />;
  if (spaceTools.includes(open.request.kind))
    return <Space key={count.current} {...props} />;
  if (open.request.kind === "eventsEditor")
    return <Rules key={count.current} {...props} />;
  if (open.request.kind === "dataBindings")
    return <Bindings key={count.current} {...props} />;
  if (open.request.kind === "subsceneLibrary")
    return <SceneLibrary key={count.current} {...props} />;
  if (open.request.kind === "simulateEvents")
    return <Simulation key={count.current} {...props} />;
  if (open.request.kind === "compareEditor")
    return <Comparison key={count.current} {...props} />;
  if (open.request.kind === "semanticLinks")
    return <SemanticLinks key={count.current} {...props} />;
  if (designTools.includes(open.request.kind))
    return <Design key={count.current} {...props} />;
  if (arrangeTools.includes(open.request.kind))
    return <Arrange key={count.current} {...props} />;
  if (open.request.kind === "fontsAndAssets")
    return <Resources key={count.current} {...props} />;
  if (open.request.kind === "layoutProblems")
    return <Inspection key={count.current} {...props} />;
  if (
    [
      "reference",
      "citation",
      "autoAgenda",
      "bibliography",
      "unlink",
      "pasteLinks",
    ].includes(open.request.kind)
  )
    return <References key={count.current} {...props} />;
  return <Insert key={count.current} {...props} />;
}
