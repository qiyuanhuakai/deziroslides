import { useEffect, useState, type ReactNode } from "react";
import { call } from "../bridge";
import type { Obj } from "../engine/plan";
import { record, submit, type ToolProps } from "./authoring";
import { options, Pick } from "./controls";
import { ToolDialog, usePreview, message } from "./toolDialog";
import { Preview, segment } from "./motion/preview";

export function Examples({ p, header }: { p: ToolProps; header: ReactNode }) {
  const { view, t } = p;
  const [key, choose] = useState("flow");
  const [sample, receive] = useState<Obj>();
  const [problem, fail] = useState("");
  const [idx, seek] = useState(0);
  useEffect(() => {
    let live = true;
    receive(undefined);
    fail("");
    seek(0);
    call<Obj>("Example", key, view.prefs.language)
      .then((v) => {
        if (live) receive(v);
      })
      .catch((e) => {
        if (live) fail(message(t, e));
      });
    return () => {
      live = false;
    };
  }, [key, view.prefs.language]);
  const commands: Obj[] = sample
    ? [
        ...["entities", "components", "datasets"].flatMap(
          (k) => sample[k]?.map((v: Obj) => record(k, v)) ?? [],
        ),
        ...sample.scenes.slice(1).map((s: Obj) => record("scenes", s)),
        {
          type: "insert_slide",
          scene: sample.scenes[0],
          slide: sample.slides[0],
          after_slide_id: view.navigator!.current,
        },
      ]
    : [];
  const preview = usePreview(p, commands, sample?.scenes[0].id, !!sample);
  const plan = preview.plan;
  return (
    <ToolDialog
      tool={p}
      wide
      action="paramSample"
      disabled={!sample || preview.pending || !!preview.problem}
      reason={problem || preview.problem}
      apply={() => submit(p, commands, undefined, sample!.slides[0].id)}
    >
      <div className="author-grid sem-work">
        <div className="fields">
          {header}
          <Pick
            label={t("paramExample")}
            options={options(
              t,
              ["flow", "comparison", "curve", "matrix", "camera", "summary"],
              "example.",
            )}
            value={key}
            change={choose}
          />
          <p>{t("example.explain")}</p>
        </div>
        <div className="fields preview-field">
          {plan && sample && !preview.pending && (
            <>
              <Preview
                tool={p}
                plan={plan}
                span={segment(
                  plan,
                  undefined,
                  Math.min(idx, plan.steps.length),
                )}
              />
              {!!plan.steps.length && (
                <Pick
                  label={t("semPreview")}
                  value={String(idx)}
                  options={[
                    ["0", t("base")],
                    ...plan.document.steps.map((s, i): [string, string] => [
                      String(i + 1),
                      i + 1 + " · " + (s.title || s.id),
                    ]),
                  ]}
                  change={(v) => seek(Number(v))}
                />
              )}
            </>
          )}
        </div>
      </div>
    </ToolDialog>
  );
}
