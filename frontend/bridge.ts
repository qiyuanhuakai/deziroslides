import { Bridge, type CanvasTheme, type Navigator } from "./generated";
import type { Obj, Plan } from "./engine/plan";
export interface View {
  files?: Obj;
  plan: Plan;
  index: number;
  prefs: Obj;
  theme: CanvasTheme;
  selection: string[];
  ortho: boolean;
  revision: number;
  scope: string;
  readOnly: boolean;
  navigator?: Navigator;
}
export const call = <T = any>(name: string, ...args: any[]): Promise<T> =>
  window.mygo!.call("Bridge." + name, ...args);
export const on = (event: string, fn: (v: any) => void) =>
  window.mygo?.on(event, fn);
export function send(action: string, value: unknown = "") {
  return Bridge.action(
    action,
    typeof value === "string" ? value : JSON.stringify(value),
  );
}
export function error(e: unknown) {
  const el = document.createElement("div");
  el.className = "warning";
  el.textContent = String(e);
  document.body.append(el);
  setTimeout(() => el.remove(), 4800);
}
window.addEventListener("unhandledrejection", (e) => error(e.reason));
