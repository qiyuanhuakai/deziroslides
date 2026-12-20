import { useState, useEffect, type ReactNode } from "react";
import { call } from "../bridge";
import type { Plan, Obj } from "../engine/plan";
import type { ToolProps } from "./authoring";
import { Dialog } from "./dialog";

export function message(t: ToolProps["t"], error: unknown) {
  const text = String(error instanceof Error ? error.message : error);
  const key = text.match(/\b[A-Z][A-Z_]{2,}\b/)?.[0] ?? text;
  return t(key) !== key
    ? t(key) + (text.includes("/") ? " " + text.slice(text.indexOf("/")) : "")
    : text;
}
export function ToolDialog({
  tool,
  title,
  action = "apply",
  children,
  apply,
  disabled,
  secondary,
  wide = false,
  reason,
}: {
  tool: ToolProps;
  title?: string;
  action?: string;
  children: ReactNode;
  apply: () => unknown;
  disabled?: boolean;
  secondary?: ReactNode;
  wide?: boolean;
  reason?: string;
}) {
  const [busy, setBusy] = useState(false),
    [failure, fail] = useState("");
  const { view, t, close, request } = tool;
  async function run() {
    if (busy || disabled) return;
    fail("");
    setBusy(true);
    try {
      await apply();
    } catch (e) {
      fail(message(t, e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog
      view={view}
      close={close}
      title={t(title ?? request.kind)}
      wide={wide}
      footer={
        <>
          {secondary}
          {!!(reason || failure) && (
            <span role="alert" className="problem">
              {reason || failure}
            </span>
          )}
          <button onClick={close}>{t("cancel")}</button>
          <button className="primary" onClick={run} disabled={busy || disabled}>
            {t(action)}
          </button>
        </>
      }
    >
      {children}
    </Dialog>
  );
}

// Preview a transaction in a read-only, revision-checked compiler. The request
// key prevents rerenders from repeatedly recompiling an unchanged document.
export function usePreview(
  { request, t }: ToolProps,
  commands: Obj[],
  scene = request.scene,
  enabled = true,
) {
  const raw = enabled
    ? JSON.stringify({ revision: request.revision, scene, commands })
    : "";
  const [result, setResult] = useState<{
    plan?: Plan;
    error?: string;
    key: string;
  }>({ key: "" });
  useEffect(() => {
    if (!raw) return;
    let live = true;
    const id = setTimeout(() => {
      call<Plan>("PreviewChanges", raw)
        .then((plan) => {
          if (live) setResult({ plan, key: raw });
        })
        .catch((e) => {
          if (live) setResult({ error: message(t, e), key: raw });
        });
    }, 130);
    return () => {
      live = false;
      clearTimeout(id);
    };
  }, [raw]);
  return {
    plan: result.plan,
    problem: result.key === raw ? result.error : undefined,
    pending: result.key !== raw,
  };
}
