import { Graph, layout } from "@dagrejs/dagre";
import {
  forceLink,
  forceSimulation,
  forceManyBody,
  forceCenter,
  forceCollide,
} from "d3-force";
import type { Obj } from "./plan";
import * as motion from "./author/model";
import { expandPath } from "./author/keyframes";
import { foldedClock, splitKey } from "./author/splitKey";
import { sampleKeys } from "./motion/keyframes";
import { curve } from "./motion/math";
import { keyTime, officeKeys } from "./author/keyframes";
import { suggestions } from "./author/matches";
export function suggest({ nodes, edges, algo, width, height }: Obj) {
  if (algo === "dagre") {
    const g = new Graph()
      .setGraph({
        rankdir: "LR",
        nodesep: 38,
        ranksep: 80,
        marginx: 40,
        marginy: 40,
      })
      .setDefaultEdgeLabel(() => ({}));
    for (const o of nodes) g.setNode(o.id, { width: o.w, height: o.h });
    for (const o of edges) g.setEdge(o.from, o.to);
    layout(g);
    const dx = (width - g.graph().width!) / 2,
      dy = (height - g.graph().height!) / 2;
    return nodes.map((o: Obj) => ({
      id: o.id,
      x: g.node(o.id).x + dx - o.w / 2,
      y: g.node(o.id).y + dy - o.h / 2,
    }));
  }
  const data = nodes.map((o: Obj) => ({
    ...o,
    x: o.x + o.w / 2,
    y: o.y + o.h / 2,
  }));
  const links = edges.map((o: Obj) => ({ source: o.from, target: o.to }));
  const sim = forceSimulation<any>(data)
    .force("center", forceCenter(width / 2, height / 2))
    .force("repel", forceManyBody().strength(-230))
    .force(
      "link",
      forceLink<any, any>(links)
        .id((o) => o.id)
        .distance(190),
    )
    .force(
      "collide",
      forceCollide<any>((o) => Math.hypot(o.w, o.h) / 2 + 15),
    )
    .stop();
  sim.tick(220);
  return data.map((o: Obj) => ({
    id: o.id,
    x: o.x - o.w / 2,
    y: o.y - o.h / 2,
  }));
}

// Dagre and D3 use bounded synchronous work here. There is no event loop
// or access to a desktop window in the layout VM.
export function bind() {
  return (input: string) => {
    const request = JSON.parse(input);
    if (request.author) {
      const {
        author,
        namespace,
        doc,
        list,
        kind,
        ids,
        objects,
        lang,
        auto,
        scheme,
      } = request;
      motion.beginBuild(namespace);
      switch (author) {
        case "expandPath":
          return JSON.stringify({ action: expandPath(request.action) });
        case "officeKeys":
          return JSON.stringify({ points: officeKeys(request.action) });
        case "splitKey":
          return JSON.stringify({
            ...splitKey(request.property, request.keys, request.t),
            folded: foldedClock(request.action ?? {}),
          });
        case "keyClock":
          return JSON.stringify({
            times: request.action.keys.map((k: Obj) =>
              keyTime(request.action, k.t),
            ),
            t: curve(request.action, request.t, true),
          });
        case "clockPositions":
          return JSON.stringify({
            keys: request.times.map((t: number) =>
              curve(request.action, t, true),
            ),
          });
        case "keyTime":
          return JSON.stringify({ value: keyTime(request.action, request.t) });
        case "sampleKeys":
          return JSON.stringify({
            value: sampleKeys(request.property, request.keys, request.t),
          });
        case "read":
          return JSON.stringify({ rows: motion.rows(doc.scene) });
        case "new":
          return JSON.stringify({
            rows: motion.makeRows(
              kind,
              ids,
              objects,
              lang,
              auto,
              list,
              doc.scene,
              doc,
            ),
          });
        case "arrange":
          return JSON.stringify({
            rows: motion.arrange(scheme, objects, doc, lang, auto),
          });
        case "write":
          return JSON.stringify(motion.command(request.scene, list));
        case "matches":
          return JSON.stringify({
            offers: suggestions(request.from, request.to),
          });
        case "suitable":
          return JSON.stringify({
            ids: motion.kinds.filter((k) => motion.suitable(objects[0], k)),
          });
        default:
          throw Error("INVALID_ACTION");
      }
    }
    return JSON.stringify(suggest(request));
  };
}
