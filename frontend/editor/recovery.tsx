import { useState, useEffect, useLayoutEffect, useRef } from "react";
import type { Draft } from "../generated";
import { call, type View } from "../bridge";
import { Deck, type Plan, size } from "../engine/plan";
import { Scene } from "../engine/scene";
import { translate } from "../i18n";
import { Dialog } from "./dialog";

export function Card({ plan, index = 0 }: { plan: Plan; index?: number }) {
  const host = useRef<HTMLDivElement>(null);
  const { width, height } = size(plan);
  useLayoutEffect(() => {
    const el = host.current!;
    const scene = new Scene(new Deck(plan), el);
    scene.show(index);
    const fit = () => {
      scene.stage.style.transform = "scale(" + el.clientWidth / width + ")";
    };
    const obs = new ResizeObserver(fit);
    obs.observe(el);
    fit();
    return () => {
      obs.disconnect();
      scene.destroy();
    };
  }, [plan, index, width]);
  return (
    <div
      className="preview-card"
      style={{ aspectRatio: width + "/" + height }}
      ref={host}
      aria-hidden
    />
  );
}

export function Recovery({ view }: { view: View }) {
  const [drafts, list] = useState<Draft[]>([]);
  const [i, choose] = useState(0);
  const [confirm, ask] = useState(false);
  const [details, show] = useState<{
    title: string;
    pages: number;
    plan: Plan;
  } | null>();
  const t = translate(view.prefs.language);
  const current = drafts[i];
  useEffect(() => {
    call<Draft[]>("Drafts").then((x) => list(x ?? []));
  }, []);
  useEffect(() => {
    if (!current) return;
    let cancel = false;
    ask(false);
    show(undefined);
    call<NonNullable<typeof details>>("InspectDraft", current.id).then(
      (x) => {
        if (!cancel) show(x);
      },
      () => {
        if (!cancel) show(null);
      },
    );
    return () => {
      cancel = true;
    };
  }, [current]);
  if (!current) return null;
  const close = () => list([]);
  const recover = async (discard: boolean) => {
    if (discard && !confirm) {
      ask(true);
      return;
    }
    if (await call("RecoverDraft", current.id, discard)) {
      if (!discard) close();
      else {
        choose(0);
        list(drafts.filter((d) => d !== current));
      }
    }
  };
  return (
    <Dialog
      view={view}
      title={t("lostDraft")}
      close={close}
      footer={
        <>
          <button className="danger" onClick={() => recover(true)}>
            {t(confirm ? "confirmDraft" : "removeDraft")}
          </button>
          <button onClick={close}>{t("later")}</button>
          <button
            disabled={!details}
            className="primary"
            onClick={() => recover(false)}
          >
            {t("recovered")}
          </button>
        </>
      }
    >
      <select
        aria-label={t("lostDraft")}
        value={i}
        onChange={(e) => choose(+e.target.value)}
      >
        {drafts.map((d, n) => (
          <option key={d.id} value={n}>
            {new Date(d.modified).toLocaleString()} ·{" "}
            {Math.ceil(d.bytes / 1024)} KB
          </option>
        ))}
      </select>
      {details ? (
        <>
          <strong>
            {details.title} · {t("pages")} {details.pages}
          </strong>
          <Card plan={details.plan} />
        </>
      ) : (
        <p>{t(details === null ? "corrupt" : "loadingPreview")}</p>
      )}
    </Dialog>
  );
}
