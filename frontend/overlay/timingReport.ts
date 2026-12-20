import type { Plan } from "../engine/plan";
import {
  seconds,
  combineVisits,
  distinctStops,
  timingKey,
  totalTime,
  downloadTimings,
  proposedHold,
  type Visit,
} from "../engine/timing";

export function report(p: Plan, visits: Visit[], t: (k: string) => string) {
  visits = combineVisits(visits);
  const byStop = new Map(visits.map((v) => [timingKey(v), v]));
  const unique = new Set(distinctStops(p.stops ?? []));
  const dlg = document.createElement("dialog");
  dlg.className = "timing-report";
  const append = (host: HTMLElement, tag: string, text = "") => {
    const el = document.createElement(tag);
    el.textContent = text;
    host.append(el);
    return el;
  };
  append(
    dlg,
    "h2",
    t("timingOverview") +
      " · " +
      seconds(totalTime(visits)) +
      " " +
      t("timingSeconds"),
  );
  const scroll = append(dlg, "section");
  let table: HTMLElement,
    page = "";
  for (const [n, stop] of (p.stops ?? []).entries()) {
    if (!unique.has(stop)) continue;
    const v = byStop.get(timingKey(stop));
    if (!v?.visits) continue;
    if (page !== stop.slideId) {
      page = stop.slideId;
      const group = visits.filter((r) => r.slideId === page);
      append(
        scroll,
        "h3",
        stop.number +
          " · " +
          stop.title +
          "   —   " +
          seconds(totalTime(group)) +
          " " +
          t("timingSeconds"),
      );
      table = append(scroll, "table");
      const head = append(table, "tr");
      for (const k of ["step", "timingActual", "timingMotion", "timingHold"])
        append(head, "th", t(k));
    }
    const row = append(table!, "tr");
    append(
      row,
      "td",
      stop.stepIndex
        ? stop.stepIndex +
            " · " +
            (p.document.steps[n - 1]?.title || stop.stepId)
        : t("base"),
    );
    for (const ms of [v.elapsedMs, v.motionMs, proposedHold(v)])
      append(row, "td", seconds(ms));
  }
  append(dlg, "p", t("timingOfflineDesc"));
  const footer = append(dlg, "footer");
  const save = append(footer, "button", t("timingSave"));
  save.className = "primary";
  save.onclick = () => downloadTimings(visits);
  append(footer, "button", t("close")).onclick = () => dlg.close();
  dlg.onclose = () => dlg.remove();
  document.body.append(dlg);
  dlg.showModal();
}
