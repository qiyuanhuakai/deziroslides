import { useEffect, useState } from "react";
import { FolderOpen, LayoutGrid, Presentation, Library } from "lucide-react";
import { error, send, type View } from "../bridge";
import type { LayoutHint } from "../generated";
import { translate } from "../i18n";
import { Dialog } from "./dialog";
import "./starter.css";

const common = ["blank", "cover", "content", "split"];

// Miniatures share the slots that ApplyLayout uses. The SVG is an editor
// control, independent of the paper, its zoom and the exported artwork.
function Diagram({ layout }: { layout: LayoutHint }) {
  return (
    <svg className="slot-preview" aria-hidden="true" viewBox="0 0 1280 720">
      {layout.slots.map(({ role, x, y, w, h }, n) => {
        const title = role === "Title",
          heading = role === "Heading",
          graphic = role === "image" || role === "chart";
        const unit = Math.min(Math.max(18, w * 0.035), 42);
        if (graphic)
          return (
            <g key={n}>
              <rect
                x={x}
                y={y}
                width={w}
                height={h}
                rx={20}
                fill="currentColor"
                opacity=".12"
              />
              {role === "image" ? (
                <>
                  <circle
                    cx={x + w * 0.68}
                    cy={y + h * 0.3}
                    r={Math.min(w, h) * 0.09}
                    fill="currentColor"
                    opacity=".65"
                  />
                  <path
                    d={`M${x} ${y + h} l${w * 0.34} ${-h * 0.62} l${w * 0.24} ${h * 0.33} l${w * 0.19} ${-h * 0.19} L${x + w} ${y + h}Z`}
                    fill="currentColor"
                    opacity=".48"
                  />
                </>
              ) : (
                [0.4, 0.66, 0.5, 0.85].map((v, i) => (
                  <rect
                    key={i}
                    x={x + w * (0.12 + 0.2 * i)}
                    y={y + h * (0.9 - v)}
                    width={w * 0.13}
                    height={h * v}
                    rx={8}
                    fill="currentColor"
                    opacity={0.36 + 0.13 * i}
                  />
                ))
              )}
            </g>
          );
        const lines =
          title || heading
            ? 1
            : Math.min(4, Math.max(1, Math.floor(h / (unit * 2.25))));
        const height = Math.min(h, title ? 65 : heading ? 44 : unit);
        return (
          <g
            key={n}
            fill={title || heading ? "currentColor" : "var(--ink)"}
            opacity={title ? 1 : heading ? 0.8 : 0.33}
          >
            {Array.from({ length: lines }, (_, i) => (
              <rect
                key={i}
                x={x}
                y={y + (title || heading ? (h - height) / 2 : i * unit * 2.25)}
                width={
                  w *
                  (title
                    ? 0.62
                    : heading
                      ? 0.73
                      : i === lines - 1
                        ? 0.56
                        : 0.92)
                }
                height={height}
                rx={height * 0.38}
              />
            ))}
          </g>
        );
      })}
    </svg>
  );
}

export function Starter({ view, hide }: { view: View; hide: () => void }) {
  const nav = view.navigator!,
    t = translate(view.prefs.language);
  const layouts = nav.layouts!;
  const [gallery, show] = useState(false);
  useEffect(() => {
    const close = (e: KeyboardEvent) => {
      if (
        e.key === "Escape" &&
        !e.isComposing &&
        !e.defaultPrevented &&
        !document.querySelector("dialog[open]") &&
        !(e.target as Element)?.closest?.(
          "input,textarea,select,[contenteditable=true],.slide-list",
        )
      )
        hide();
    };
    window.addEventListener("keydown", close);
    return () => window.removeEventListener("keydown", close);
  }, [hide]);
  function option(hint: LayoutHint) {
    const label = hint.title || t(hint.id);
    return (
      <button
        key={hint.id}
        className="start-option"
        type="button"
        data-layout={hint.id}
        title={label}
        aria-label={label}
        onClick={() => {
          if (hint.id === "blank" && !hint.title) {
            hide();
            return;
          }
          send("page.layout", {
            id: nav.current,
            layout: hint.id,
            revision: view.revision,
          }).catch(error);
        }}
      >
        <Diagram layout={hint} />
        <span>{label}</span>
      </button>
    );
  }
  return (
    <div
      className="starter"
      onMouseDown={(e) => e.stopPropagation()}
      onDoubleClick={(e) => e.stopPropagation()}
    >
      <section className="float start-panel" aria-label={t("starterLayout")}>
        <div className="start-head">
          <strong>{t("starterLayout")}</strong>
          <button
            type="button"
            className="more-layouts"
            onClick={() => show(true)}
          >
            <LayoutGrid />
            {t("allLayouts")}
          </button>
        </div>
        <div className="starter-list">
          {common
            .map((id) => layouts.find((v) => v.id === id))
            .filter((l): l is LayoutHint => !!l)
            .map(option)}
        </div>
        {nav.welcome && (
          <div className="start-links">
            <button type="button" onClick={() => send("open")}>
              <FolderOpen />
              {t("openProject")}
            </button>
            <button type="button" onClick={() => send("fileLibrary")}>
              <Library />
              {t("fileLibrary")}
            </button>
            <button
              type="button"
              className="start-example"
              onClick={() => send("example")}
            >
              <Presentation />
              {t("tryExample")}
            </button>
          </div>
        )}
      </section>
      {gallery && (
        <Dialog
          title={t("allLayouts")}
          close={() => show(false)}
          view={view}
          wide
        >
          <div className="layout-gallery">{layouts.map(option)}</div>
        </Dialog>
      )}
    </div>
  );
}
