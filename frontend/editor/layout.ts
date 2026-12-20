import { Graph, layout } from "@dagrejs/dagre";
import {
  forceLink,
  forceSimulation,
  forceManyBody,
  forceCenter,
  forceCollide,
} from "d3-force";
import { Obj } from "../engine/plan";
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
