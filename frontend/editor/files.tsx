import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import {
  ChevronLeft,
  ChevronRight,
  FolderOpen,
  FileText,
  Clapperboard,
  PanelsTopLeft,
  Play,
  Pause,
  TriangleAlert,
  ShieldCheck,
  Save,
  Images,
} from "lucide-react";
import { call, send, type View } from "../bridge";
import { translate } from "../i18n";
import { Deck, size, type Plan, type Obj } from "../engine/plan";
import { Display } from "../engine/display";
import { Scene } from "../engine/scene";
import { Check } from "./dataset";
import { IconButton } from "./toolbar";
import { Pick } from "./controls";
import { Dialog } from "./dialog";
import { message } from "./toolDialog";
import "./files.css";

type T = (key: string) => string;
function ScenePreview({ plan, lang, t }: { plan: Plan; lang: string; t: T }) {
  const root = useRef<HTMLDivElement>(null);
  const display = useRef<Display | undefined>(undefined);
  const [at, seek] = useState(0),
    [running, run] = useState(false);
  const { width, height } = size(plan);
  const count = plan.steps.length;
  useLayoutEffect(() => {
    seek(0);
    run(false);
    const node = root.current!;
    const d = new Display(new Scene(new Deck(plan), node), lang);
    display.current = d;
    const fit = () => d.resize(node.clientWidth / width);
    const obs = new ResizeObserver(fit);
    obs.observe(node);
    fit();
    d.still(0);
    return () => {
      obs.disconnect();
      d.destroy();
      display.current = undefined;
    };
  }, [plan, lang, width]);
  useEffect(() => {
    const d = display.current;
    if (!d) return;
    const index = Math.min(at, count);
    if (!running || index === 0) {
      d.still(index);
      return;
    }
    let raf = 0,
      started = performance.now();
    const ms = plan.steps[index - 1]?.durationMs ?? 0;
    function next(now: number) {
      const elapsed = Math.min(ms, Math.max(0, now - started));
      d!.draw(index, elapsed);
      if (elapsed < ms) raf = requestAnimationFrame(next);
      else run(false);
    }
    raf = requestAnimationFrame(next);
    return () => cancelAnimationFrame(raf);
  }, [at, running, plan, count]);
  return (
    <div className="package-preview">
      <div
        className="package-screen"
        style={{
          aspectRatio: width + "/" + height,
          maxWidth: Math.max(40, (260 * width) / height),
        }}
        ref={root}
      />
      {count > 0 && (
        <div className="preview-buttons float">
          <IconButton
            label={t("prev")}
            disabled={at === 0}
            onClick={() => {
              run(false);
              seek(at - 1);
            }}
          >
            <ChevronLeft />
          </IconButton>
          <IconButton
            label={t(running ? "pause" : "preview")}
            onClick={() => {
              if (!running) seek(at === count ? 1 : at + 1);
              run(!running);
            }}
          >
            {running ? <Pause /> : <Play />}
          </IconButton>
          <span aria-live="polite">
            {at ? t("step") + " " + at : t("base")} / {count}
          </span>
          <IconButton
            label={t("next")}
            disabled={at === count}
            onClick={() => {
              run(false);
              seek(at + 1);
            }}
          >
            <ChevronRight />
          </IconButton>
        </div>
      )}
    </div>
  );
}

function Review({ data, t }: { data: Obj; t: T }) {
  const fields = [
    "slides",
    "scenes",
    "assets",
    "datasets",
    "variables",
    "masters",
    "layouts",
  ];
  return (
    <div className="package-audit">
      <div className="package-counts">
        {fields
          .filter((k) => data.counts?.[k])
          .map((k) => (
            <span key={k}>
              {t("pkg." + k)} <b>{data.counts[k]}</b>
            </span>
          ))}
      </div>
      {["text", "files", "data", "fonts", "conflicts"].map(
        (key) =>
          data[key]?.length > 0 && (
            <details key={key}>
              <summary>
                {t("pkg." + key)} · {data[key].length}
              </summary>
              <ul>
                {data[key].map((item: string, n: number) => (
                  <li key={n}>{item}</li>
                ))}
              </ul>
            </details>
          ),
      )}
    </div>
  );
}

function ToolbarTabs({
  tabs,
  active,
  select,
  t,
}: {
  tabs: string[];
  active: string;
  select: (s: string) => void;
  t: T;
}) {
  return (
    <div className="package-tabs float">
      {tabs.map((k) => (
        <button key={k} aria-pressed={active === k} onClick={() => select(k)}>
          {t("fileTab." + k)}
        </button>
      ))}
    </div>
  );
}

function Saving({ state, t }: { state: Obj; t: T }) {
  return (
    <div className="saving-file float" role="status">
      <Save size={16} />
      <span>
        {t(state.cancelled ? "CANCELLED" : state.progress || "buildingIndex")}
      </span>
      {state.progress && state.progress !== "cancellingWrite" && (
        <button onClick={() => send("files.cancel")}>{t("cancel")}</button>
      )}
    </div>
  );
}

function Panel({ state, view }: { state: Obj; view: View }) {
  const t = translate(view.prefs.language);
  const { mode, token, name } = state,
    data = state.data ?? {};
  const [tab, select] = useState<string>(data.tab ?? "recent");
  const [selection, chooseSelection] = useState(false),
    [scene, chooseScene] = useState<string>(data.scene ?? "");
  const [examples, include] = useState(false),
    [resolve, setResolve] = useState(""),
    [rebind, bind] = useState<Record<string, string>>({});
  const [placement, place] = useState(""),
    [targetTheme, setTheme] = useState(false),
    [label, setLabel] = useState("");
  const [cover, setCover] = useState(data.cover ?? ""),
    [disable, setDisabled] = useState(!!data.disabled);
  const [detail, update] = useState<Obj>({}),
    [pending, loading] = useState(true),
    [busy, wait] = useState(false);
  const [warning, warn] = useState("");
  const fields = {
    token,
    tab,
    selection,
    scene,
    examples,
    resolve,
    rebind,
    mode: placement,
    targetTheme,
    cover,
    disable,
  };
  const request = JSON.stringify({
    ...fields,
    tab: mode === "library" ? "" : tab,
  });
  useEffect(() => {
    if (!["library", "insert", "share", "rescue"].includes(mode)) {
      loading(false);
      return;
    }
    let stale = false;
    loading(true);
    warn("");
    const timer = window.setTimeout(
      () =>
        call<Obj>("FileReview", request)
          .then(
            (next) => {
              if (!stale) update(next);
            },
            (e) => {
              if (!stale) {
                update({});
                warn(message(t, e));
              }
            },
          )
          .finally(() => {
            if (!stale) loading(false);
          }),
      mode === "share" ? 100 : 0,
    );
    return () => {
      stale = true;
      clearTimeout(timer);
    };
  }, [request, mode]);
  async function command(action: string, extra: Obj = {}) {
    if (state.progress || busy) return;
    wait(true);
    warn("");
    try {
      await send("files.command", { ...fields, action, label, ...extra });
    } catch (e) {
      warn(message(t, e));
    } finally {
      wait(false);
    }
  }
  const close = () => command("close");
  const button = (
    action: string,
    key: string,
    main = false,
    extra: Obj = {},
    blocked = false,
  ) => (
    <button
      key={key}
      className={main ? "primary" : ""}
      disabled={blocked || busy || !!state.progress}
      onClick={() => command(action, extra)}
    >
      {t(key)}
    </button>
  );
  const review = detail.review;
  const problems: Obj[] = review?.issues ?? [];
  const restricted =
    pending ||
    busy ||
    !!state.progress ||
    !!problems.length ||
    !!warning ||
    view.readOnly;
  let body: ReactNode, actions: ReactNode;
  const poster = (url?: string) =>
    url ? (
      <img className="package-poster" src={url} alt={t("fileCover")} />
    ) : (
      <div className="package-placeholder">
        <FileText size={52} />
      </div>
    );
  const audit = review && <Review data={review} t={t} />;
  const player = detail.plan ? (
    <ScenePreview plan={detail.plan} lang={view.prefs.language} t={t} />
  ) : null;
  const errors = problems.length > 0 && (
    <div className="package-problems" role="alert">
      <strong>{t("packageFix")}</strong>
      {problems.map((p, i) => (
        <div key={i}>
          <span>
            {t(p.code)} · {p.path} {(p.ids ?? []).join(" / ")}
          </span>
          {mode === "share" &&
            tab === "scene" &&
            selection &&
            data.ids?.length > 0 &&
            p.ids?.at(-1) && (
              <Pick
                label={t("rebind")}
                value={rebind[p.ids.at(-1)] ?? ""}
                options={[["", t("pickTarget")], ...data.ids]}
                change={(id) => bind({ ...rebind, [p.ids.at(-1)]: id })}
              />
            )}
        </div>
      ))}
    </div>
  );
  if (mode === "library") {
    const items = (detail.items ?? []).filter(
      (item: Obj) => tab === "recent" || item.kind === tab,
    );
    body = (
      <>
        <ToolbarTabs
          t={t}
          tabs={["recent", "template", "scene"]}
          active={tab}
          select={select}
        />
        <div className="package-browser float">
          <button
            className="primary"
            onClick={() =>
              command("browse", {
                mode:
                  tab === "scene"
                    ? "fileInsert"
                    : tab === "template"
                      ? "fromTemplate"
                      : "open",
              })
            }
          >
            <FolderOpen />
            {t(
              tab === "scene"
                ? "fileInsert"
                : tab === "template"
                  ? "fromTemplate"
                  : "openProject",
            )}
          </button>
          {tab !== "recent" &&
            button(
              "browse",
              tab === "scene" ? "editScene" : "editTemplate",
              false,
              { mode: tab === "scene" ? "editScene" : "editTemplate" },
            )}
        </div>
        {!pending && !items.length && (
          <div className="package-empty">
            <Images size={36} />
            <p>{t("noRecent." + tab)}</p>
          </div>
        )}
        <div className="package-grid">
          {items.map((item: Obj) => {
            const Glyph =
              item.kind === "template"
                ? PanelsTopLeft
                : item.kind === "scene"
                  ? Clapperboard
                  : FileText;
            return (
              <article key={item.index}>
                <button
                  title={item.name}
                  className="open-package"
                  onClick={() => command("recent", { index: item.index })}
                >
                  {item.poster ? <img src={item.poster} alt="" /> : <Glyph />}
                  <strong>{item.info?.title || item.name}</strong>
                  <small>{item.name}</small>
                  <span>
                    {item.error ? t(item.error) : t("format." + item.kind)}{" "}
                    {item.info?.pageCount
                      ? " · " + item.info.pageCount + " " + t("pages")
                      : ""}
                  </span>
                </button>
                {["template", "scene"].includes(item.kind) && (
                  <button
                    className="edit-package"
                    onClick={() =>
                      command("recent", {
                        index: item.index,
                        mode:
                          item.kind === "template"
                            ? "editTemplate"
                            : "editScene",
                      })
                    }
                  >
                    {t(item.kind === "template" ? "editTemplate" : "editScene")}
                  </button>
                )}
              </article>
            );
          })}
        </div>
      </>
    );
    actions = (
      <>
        {tab === "recent" && items.length > 0 && button("clear", "clearRecent")}
        {button("close", "close")}
      </>
    );
  } else if (mode === "share") {
    const tabKeys = ["presentation", "template", "scene", "JSON", "cover"];
    body = (
      <>
        <ToolbarTabs tabs={tabKeys} active={tab} select={select} t={t} />
        {tab === "presentation" || tab === "JSON" ? (
          <div className="package-privacy">
            <TriangleAlert />
            <div>
              <strong>{t("editableWarning")}</strong>
              <p>{t("shareSourceHelp")}</p>
              {tab === "JSON" && <p>{t("compatibilityHelp")}</p>}
              {data.kind !== "presentation" && <p>{t("wrapperNote")}</p>}
            </div>
          </div>
        ) : tab === "cover" ? (
          <div className="package-layout">
            <div className="package-choices">
              <Check
                value={!disable}
                change={(v) => setDisabled(!v)}
                label={t("embedPreviews")}
              />
              <Pick
                label={t("fileCover")}
                value={cover}
                disabled={disable}
                change={setCover}
                options={[
                  ["", t("autoCover")],
                  ...(data.pages ?? []).map((p: Obj) => [p.id, p.title]),
                ]}
              />
              <p className="hint">
                {t(disable ? "previewOffHelp" : "coverHelp")}
              </p>
            </div>
            {!disable && poster(pending ? undefined : detail.cover)}
          </div>
        ) : (
          <div className="package-layout">
            <div className="package-choices">
              {tab === "template" ? (
                <>
                  <p>{t("templateHelp")}</p>
                  <Check
                    label={t("examplePages")}
                    value={examples}
                    change={include}
                  />
                  <p className="hint">{t("templatePrivacy")}</p>
                </>
              ) : (
                <>
                  {!!data.selection && (
                    <Check
                      value={selection}
                      label={t("extractSelected") + " (" + data.selection + ")"}
                      change={(v) => {
                        chooseSelection(v);
                        bind({});
                        setResolve("");
                      }}
                    />
                  )}
                  <Pick
                    label={t("extractSource")}
                    value={scene}
                    disabled={selection}
                    options={(data.scenes ?? []).map((s: Obj) => [
                      s.id,
                      s.title,
                    ])}
                    change={(v) => {
                      chooseScene(v);
                      bind({});
                      setResolve("");
                    }}
                  />
                  <p className="hint">{t("extractHelp")}</p>
                  {(!!problems.length ||
                    resolve ||
                    Object.keys(rebind).length > 0) && (
                    <Pick
                      label={t("externalRefs")}
                      value={resolve}
                      change={(v) => {
                        setResolve(v);
                        bind({});
                      }}
                      options={[
                        ["", t("checkDependencies")],
                        ...(selection
                          ? [
                              ["expand", t("expandSelection")] as [
                                string,
                                string,
                              ],
                            ]
                          : []),
                        ["detach", t("detachExternal")],
                      ]}
                    />
                  )}
                  {Object.keys(rebind).length > 0 && (
                    <button onClick={() => bind({})}>{t("clearRebind")}</button>
                  )}
                </>
              )}
              {audit}
              {errors}
            </div>
            {player ?? (
              <div className="package-empty">
                <ShieldCheck size={30} />
                {t("reviewContents")}
              </div>
            )}
          </div>
        )}
      </>
    );
    actions = (
      <>
        {button("close", "cancel")}
        {button("save", "fileSave." + tab, true, {}, restricted)}
      </>
    );
  } else if (mode === "insert") {
    const ordinary =
      review?.entryPoint?.mode === "component" && !review?.requiresTimeline;
    const current = placement || (ordinary ? "component" : "page");
    body = (
      <div className="package-layout">
        <div className="package-choices">
          <strong className="file-name">{name}</strong>
          <Pick
            label={t("insertMode")}
            value={current}
            change={place}
            disabled={view.readOnly}
            options={[
              ...(ordinary
                ? [["component", t("asComponent")] as [string, string]]
                : []),
              ["page", t("asPage")],
              ["child", t("asChild")],
            ]}
          />
          {current === "child" && (
            <label>
              {t("entryLabel")}
              <input
                value={label}
                placeholder={name}
                onChange={(e) => setLabel(e.target.value)}
              />
            </label>
          )}
          <Check
            value={targetTheme}
            change={setTheme}
            label={t("useDestinationTheme")}
          />
          {review && (
            <p className="hint">
              {t("fitScale")} · {Math.round(review.scale * 100)}%<br />
              {t(review.requiresTimeline ? "timelineOnly" : "independentCopy")}
            </p>
          )}
          {audit}
          {errors}
        </div>
        {player}
      </div>
    );
    actions = (
      <>
        {button("source", "editScene")}
        {button("close", "close")}
        {button(
          "insert",
          "fileInsert",
          true,
          { mode: current },
          restricted || !review,
        )}
      </>
    );
  } else if (mode === "conflict") {
    body = <p>{t(data.busy ? "saveFileBusy" : "saveConflictHelp")}</p>;
    actions = (
      <>
        {button("close", "cancel")}
        {data.reload && button("reload", "reloadFile")}
        {button("retry", "retryWrite")}
        {button("copy", "saveAs", true)}
      </>
    );
  } else if (mode === "diagnostic") {
    const info = data.info,
      reason = data.problem?.code || info?.reason;
    body = (
      <div className="package-layout">
        <div className="package-choices">
          <strong className="file-name">{name}</strong>
          <p>{t(reason)}</p>
          {info && (
            <p>
              {t("format." + info.kind)} · {info.formatVersion} · {t("pages")}{" "}
              {info.pageCount}
            </p>
          )}
          {info?.suggested && (
            <p>
              {t("suggestedName")}
              <br />
              <b>{info.suggested}</b>
            </p>
          )}
          {!info?.readOnly && !data.canRescue && <p>{t("tryBackup")}</p>}
          <small>
            {reason} {data.problem?.path}
          </small>
        </div>
        {poster(data.cover)}
      </div>
    );
    actions = (
      <>
        {button("close", "close")}
        {info?.reason === "KIND_MISMATCH" &&
          button("inspect", "inspectReadonly", true)}
        {data.canRescue && button("rescue", "rescue", true)}
      </>
    );
  } else if (mode === "rescue") {
    const report = detail.report;
    body = (
      <>
        <p>{t("rescueHelp")}</p>
        {report && (
          <>
            <strong>
              {t("recoverable")} · {report.recovered.length}
            </strong>
            <p>{report.recovered.join(" · ")}</p>
            {report.removed.length > 0 && (
              <p className="problem">
                {t("omittedPages")} · {report.removed.join(" · ")}
              </p>
            )}
            {report.issues.map((loss: Obj, i: number) => (
              <div className="package-loss float" key={i}>
                <div>
                  <b>
                    {loss.id} · {t(loss.repaired ? "relinked" : loss.code)}
                  </b>
                  <p className="hint">
                    {t("affectedUses")} · {loss.pages?.join(", ") || "—"}
                  </p>
                </div>
                {loss.collection === "assets" &&
                  button("relink", "locateMedia", false, { id: loss.id })}
              </div>
            ))}
          </>
        )}
      </>
    );
    actions = (
      <>
        {button("close", "cancel")}
        {button(
          "save",
          "saveRescued",
          true,
          {},
          pending || !report?.recovered.length,
        )}
      </>
    );
  }
  return (
    <Dialog
      wide={mode !== "conflict"}
      view={view}
      title={t("fileDialog." + mode)}
      close={close}
      footer={
        <>
          {state.progress ? (
            <Saving state={state} t={t} />
          ) : (
            <>
              {state.cancelled && <span role="status">{t("CANCELLED")}</span>}
              {pending && (
                <span className="hint" role="status">
                  {t("loadingPreview")}
                </span>
              )}
              {!!warning && (
                <span className="problem" role="alert">
                  {warning}
                </span>
              )}
              {actions}
            </>
          )}
        </>
      }
    >
      {body}
    </Dialog>
  );
}

export function Files({ view }: { view: View }) {
  const state = view.files;
  if (!state) return null;
  if (state.mode) return <Panel key={state.token} view={view} state={state} />;
  if (state.progress || state.indexing || state.cancelled)
    return <Saving state={state} t={translate(view.prefs.language)} />;
  return null;
}
