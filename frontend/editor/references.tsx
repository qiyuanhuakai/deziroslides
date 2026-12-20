import { useState } from "react";
import { call, send } from "../bridge";
import { size, type Obj } from "../engine/plan";
import {
  type ToolProps,
  definitions,
  record,
  createOrEdit,
  patch,
  submit,
  uid,
} from "./authoring";
import { ToolDialog, message } from "./toolDialog";

type SelectionProps = ToolProps & { original?: Obj };
export function References(props: ToolProps) {
  const { request, doc, t } = props;
  const original = definitions(doc.scene).find((o) => o.id === request.target);
  if (request.kind === "pasteLinks") return <PasteLinks {...props} />;
  if (request.kind === "unlink") {
    const run = () =>
      request.extra?.commands
        ? submit(props, request.extra.commands, [], request.extra.focus)
        : send("unlinkDelete", request).then(props.close);
    return (
      <ToolDialog
        tool={props}
        title="removeAssociation"
        action="unlinkDelete"
        apply={run}
      >
        <p>{t("confirmUnlink")}</p>
      </ToolDialog>
    );
  }
  if (request.kind === "citation")
    return <Library {...props} original={original} />;
  if (request.kind === "reference" && !original?.data?.variant)
    return <CrossReference {...props} original={original} />;
  return <ListBuilder {...props} original={original} />;
}
function PasteLinks(props: ToolProps) {
  const { request, t } = props;
  const {
    problems,
    available,
    operation,
    receipt,
    id,
    ids,
    section,
    objects,
    index,
    workspace,
  } = request.extra!;
  const choices: string[] = available ?? [];
  const [detach, setDetach] = useState<Record<number, boolean>>({});
  const count = choices.filter((_, i) => !detach[i]).length;
  const duplicate = operation && operation !== "page.paste";
  return (
    <ToolDialog
      tool={props}
      title="outsideLinks"
      action={
        duplicate
          ? "copyWithChoices"
          : count
            ? "pasteWithChoices"
            : "pasteAsStaticLinks"
      }
      apply={() =>
        send(objects ? "paste" : (operation ?? "page.paste"), {
          scene: request.scene,
          index,
          id,
          ids,
          section,
          receipt,
          workspace,
          detach,
          revision: request.revision,
        }).then(props.close)
      }
    >
      {choices.length > 0 && (
        <div className="copy-associations">
          <p>{t("chooseAssociations")}</p>
          {choices.length > 1 && (
            <button
              type="button"
              className="check-all"
              onClick={() =>
                setDetach(
                  count === choices.length
                    ? Object.fromEntries(choices.map((_, i) => [i, true]))
                    : {},
                )
              }
            >
              {t(count === choices.length ? "detachAllLinks" : "keepAllLinks")}
            </button>
          )}
          {choices.map((text, i) => (
            <label key={i} className="check">
              <input
                type="checkbox"
                checked={!detach[i]}
                onChange={(event) =>
                  setDetach({ ...detach, [i]: !event.target.checked })
                }
              />
              <span>{text}</span>
            </label>
          ))}
        </div>
      )}
      {problems?.length > 0 && (
        <>
          <p>{t(objects ? "pasteObjectsHint" : "pasteLinksHint")}</p>
          <ul>
            {(problems as string[]).map((text, i) => (
              <li key={i}>{text}</li>
            ))}
          </ul>
        </>
      )}
    </ToolDialog>
  );
}
function insertLabel(props: SelectionProps, data: Obj, library: Obj[] = []) {
  const { original, request, view } = props;
  const { width, height } = size(view.plan);
  const k = Math.min(width / 1280, height / 720),
    id = original?.id ?? uid(request.kind);
  const element = {
    type: request.kind,
    id,
    x: width / 2 - 88 * k,
    y: height / 2 - 20 * k,
    w: 176 * k,
    h: 40 * k,
    role: "Citation",
    ...data,
  };
  const command = original
    ? patch(request.scene, id, data)
    : createOrEdit(props, element, false);
  return submit(props, [...library, command], [id]);
}
const doi = (o: Obj) =>
  String(o.doi ?? "")
    .trim()
    .toLowerCase()
    .replace(/^(?:doi:\s*|https?:\/\/(?:dx\.)?doi\.org\/)/, "")
    .trim();
function Library(props: SelectionProps) {
  const { t, doc, original } = props;
  const [records, setRecords] = useState<Obj[]>(doc.references ?? []);
  const [selection, select] = useState<string[]>(
    original?.citationIds ??
      (original?.referenceId ? [original.referenceId] : []),
  );
  const [draft, set] = useState<Obj>({});
  const [filter, search] = useState("");
  const [bib, paste] = useState("");
  const [loading, load] = useState(false);
  const [notice, note] = useState("");
  const [failure, fail] = useState("");
  const visible = records.filter((o) =>
    [o.title, o.author, o.doi, o.year]
      .join(" ")
      .toLowerCase()
      .includes(filter.trim().toLowerCase()),
  );
  function merge(entries: Obj[]) {
    const next = [...records],
      chosen = new Set(selection);
    let duplicates = 0;
    for (const o of entries) {
      const old = next.find((x) => doi(o) && doi(x) === doi(o));
      if (old && old.id !== o.id) {
        if (o.id && next.some((x) => x.id === o.id))
          throw Error(t("DUPLICATE_DOI"));
        duplicates++;
        chosen.add(old.id);
        continue;
      }
      const ref = { ...o, doi: doi(o), id: o.id || uid("ref") };
      const index = next.findIndex((x) => x.id === ref.id);
      if (index < 0) next.push(ref);
      else next[index] = ref;
      chosen.add(ref.id);
    }
    setRecords(next);
    select([...chosen]);
    search("");
    note(duplicates ? t("doiDuplicates") + " · " + duplicates : "");
    fail("");
  }
  function saveDraft() {
    if (!draft.title?.trim()) {
      fail(t("refEmpty"));
      return;
    }
    try {
      merge([draft]);
      set({});
    } catch (e) {
      fail(message(t, e));
    }
  }
  async function importFile(source: string) {
    try {
      merge(await call<Obj[]>("ImportBibTeX", source));
      paste("");
    } catch (e) {
      fail(message(t, e));
    }
  }
  async function lookup() {
    load(true);
    fail("");
    try {
      set({ ...draft, ...(await call<Obj>("LookupDOI", draft.doi)) });
    } catch (e) {
      fail(message(t, e));
    } finally {
      load(false);
    }
  }
  const commands = records
    .filter((o) => !doc.references?.includes(o))
    .map((o) => record("references", o));
  const toggle = (id: string) =>
    select(
      selection.includes(id)
        ? selection.filter((x) => x !== id)
        : [...selection, id],
    );
  const modified = Object.keys(draft).length > 0 && !records.includes(draft);
  return (
    <ToolDialog
      tool={props}
      title="referencesMenu"
      wide
      reason={failure}
      action={original ? "apply" : "insertCite"}
      disabled={!selection.length || modified || loading}
      apply={() => insertLabel(props, { citationIds: selection }, commands)}
      secondary={
        <button
          className="side-action"
          disabled={!commands.length || modified}
          onClick={() =>
            submit(props, commands).catch((e) => fail(message(t, e)))
          }
        >
          {t("saveLibrary")}
        </button>
      }
    >
      <div className="author-grid">
        <div className="fields">
          <strong>
            {t("refList")} · {records.length}
          </strong>
          <input
            type="search"
            placeholder={t("findReference")}
            value={filter}
            onChange={(e) => search(e.target.value)}
          />
          <div className="library-list">
            {visible.map((o) => (
              <div key={o.id} className="panel-line">
                <label className="check">
                  <input
                    type="checkbox"
                    checked={selection.includes(o.id)}
                    onChange={() => toggle(o.id)}
                  />
                  <span>
                    {o.title || o.doi || o.key}
                    <br />
                    <span className="hint">
                      {[o.author, o.year, o.journal]
                        .filter(Boolean)
                        .join(" · ")}
                    </span>
                  </span>
                </label>
                <button
                  disabled={loading || modified}
                  onClick={() => {
                    set(o);
                    fail("");
                  }}
                >
                  {t("refEdit")}
                </button>
              </div>
            ))}
            {!visible.length && (
              <p className="hint">
                {t(records.length ? "noRefResults" : "selectCite")}
              </p>
            )}
          </div>
          <div>
            {t("refSelected")} · {selection.length}
          </div>
          <span className="hint">{t("refHint")}</span>
          {notice && <span role="status">{notice}</span>}
          <details open={!records.length}>
            <summary>{t("importBib")}</summary>
            <div className="fields">
              <input
                type="file"
                accept=".bib,.bibtex,.txt,text/plain"
                onChange={(e) => {
                  const file = e.target.files?.[0];
                  if (file)
                    file
                      .text()
                      .then(importFile)
                      .catch((e) => fail(message(t, e)));
                }}
              />
              <textarea
                placeholder={t("inputBib")}
                value={bib}
                onChange={(e) => paste(e.target.value)}
              />
              <button disabled={!bib.trim()} onClick={() => importFile(bib)}>
                {t("importBib")}
              </button>
            </div>
          </details>
        </div>
        <fieldset className="fields" disabled={loading}>
          <strong>{t(draft.id ? "refEdit" : "newReference")}</strong>
          <div className="panel-line">
            <input
              aria-label="DOI"
              placeholder="DOI"
              value={draft.doi || ""}
              onChange={(e) => set({ ...draft, doi: e.target.value })}
            />
            <button disabled={!draft.doi} onClick={lookup}>
              {t(loading ? "readDOI" : "lookupDOI")}
            </button>
          </div>
          <span className="hint">{t("doiPrivacy")}</span>
          {["Title", "Author", "Year", "Journal"].map((field) => {
            const key = field.toLowerCase();
            return (
              <label key={key}>
                {t("ref" + field)}
                <input
                  value={draft[key] || ""}
                  onChange={(e) => set({ ...draft, [key]: e.target.value })}
                />
              </label>
            );
          })}
          <div className="panel-line">
            <button
              disabled={!Object.keys(draft).length}
              onClick={() => {
                set({});
                fail("");
              }}
            >
              {t("cancel")}
            </button>
            <button disabled={!modified} onClick={saveDraft}>
              {t(draft.id ? "apply" : "appendToLibrary")}
            </button>
          </div>
        </fieldset>
      </div>
    </ToolDialog>
  );
}

function CrossReference(props: SelectionProps) {
  const { t, doc, request, original } = props;
  const key = original?.referenceKey;
  const possible = (s: Obj) =>
    s.elements.filter((e: Obj) =>
      ["image", "svg", "chart", "table", "figure", "equation"].includes(e.type),
    );
  const scenes: Obj[] = doc.scenes.filter((s: Obj) => possible(s).length);
  const [scene, switchTo] = useState(key?.sceneId || request.scene);
  const target = scenes.find((s) => s.id === scene) || scenes[0];
  const elements: Obj[] = target ? possible(target) : [];
  const [id, choose] = useState(key?.elementId || request.ids?.[0]);
  const active = elements.find((e) => e.id === id) || elements[0];
  const [itemId, panel] = useState(key?.itemId || "");
  const [start, prefix] = useState<string | undefined>(original?.data?.prefix);
  const [suffix, finish] = useState(original?.data?.suffix || "");
  const name = (e: Obj) =>
    t(
      e.type === "table"
        ? "tableName"
        : e.type === "equation"
          ? "eqName"
          : "figName",
    );
  const before = start ?? (active ? name(active) + " " : "");
  return (
    <ToolDialog
      tool={props}
      disabled={!active}
      apply={() =>
        insertLabel(props, {
          referenceKey: { sceneId: target.id, elementId: active.id, itemId },
          data: { prefix: before, suffix },
        })
      }
    >
      {!active ? (
        <p>{t("noTargets")}</p>
      ) : (
        <>
          <label>
            {t("targetPage")}
            <select
              value={target.id}
              onChange={(e) => {
                switchTo(e.target.value);
                panel("");
                choose("");
              }}
            >
              {scenes.map((s) => (
                <option key={s.id} value={s.id}>
                  {doc.slides.find((p: Obj) => p.id === s.slideId)?.title ||
                    s.title ||
                    s.id}{" "}
                  · {s.id}
                </option>
              ))}
            </select>
          </label>
          <label>
            {t("targetObject")}
            <select
              value={active.id}
              onChange={(e) => {
                choose(e.target.value);
                panel("");
              }}
            >
              {elements.map((e) => (
                <option key={e.id} value={e.id}>
                  {name(e)}　{e.name || e.caption || e.id}
                </option>
              ))}
            </select>
          </label>
          {active.items?.length > 0 && (
            <label>
              {t("refItem")}
              <select value={itemId} onChange={(e) => panel(e.target.value)}>
                <option value="">{t("allPanels")}</option>
                {active.items.map((it: Obj, i: number) => (
                  <option key={i} value={it.id} disabled={!it.id}>
                    {String.fromCharCode(65 + i)}　{it.name}
                  </option>
                ))}
              </select>
            </label>
          )}
          <div className="pair">
            <label>
              {t("prefix")}
              <input value={before} onChange={(e) => prefix(e.target.value)} />
            </label>
            <label>
              {t("suffix")}
              <input value={suffix} onChange={(e) => finish(e.target.value)} />
            </label>
          </div>
          <p className="hint">{t("refGlobal")}</p>
        </>
      )}
    </ToolDialog>
  );
}
function ListBuilder(props: SelectionProps) {
  const { doc, original, view, t, request } = props;
  const data = original?.data;
  const agenda =
    (data?.variant || request.kind) === "agenda" ||
    request.kind === "autoAgenda";
  const variant = agenda ? "agenda" : "bibliography";
  const count = agenda
    ? view
        .navigator!.sections.flatMap((s) => s.pages)
        .filter(
          (p) =>
            !p.hidden &&
            !doc.slides.find((s: Obj) => s.id === p.id)?.["x-agenda"],
        ).length
    : (doc.cited?.length ?? 0);
  const [limit, perPage] = useState<number>(data?.limit ?? (agenda ? 10 : 5));
  const [start, from] = useState<number>((data?.start ?? 0) + 1);
  const total = Math.ceil(count / Math.max(1, limit));
  const apply = () => {
    if (original)
      return submit(
        props,
        [
          patch(request.scene, original.id, {
            data: { variant, limit, start: start - 1 },
          }),
        ],
        [original.id],
      );
    const { width, height } = size(view.plan);
    const k = Math.min(width / 1280, height / 720);
    let prev = agenda
      ? view.navigator!.current
      : doc.sections.flatMap((s: Obj) => s.slideIds).at(-1);
    const batch: Obj[] = [];
    for (let i = 0; i < total; i++) {
      const slide = {
        id: uid("p"),
        title:
          t(agenda ? "agenda" : "references") +
          (total > 1 ? "  " + (i + 1) + " / " + total : ""),
        "x-agenda": agenda,
      };
      const scene = {
        id: uid("s"),
        base: {
          elements: [
            {
              id: uid("heading"),
              type: "text",
              role: "Heading",
              content: slide.title,
              x: 72 * k,
              y: 50 * k,
              w: width - 144 * k,
              h: 74 * k,
            },
            {
              id: uid("list"),
              type: "reference",
              role: agenda ? "Body" : "Citation",
              x: 75 * k,
              y: 145 * k,
              w: width - 150 * k,
              h: height - 218 * k,
              style: { verticalAlign: "top" },
              data: { variant, limit, start: i * limit },
            },
          ],
        },
        steps: [],
      };
      batch.push({ type: "insert_slide", after_slide_id: prev, slide, scene });
      prev = slide.id;
    }
    return submit(props, batch, [], batch[0].slide.id);
  };
  return (
    <ToolDialog
      tool={props}
      title={agenda ? "autoAgenda" : "bibliography"}
      disabled={
        !count ||
        limit < 1 ||
        limit > 50 ||
        start < 1 ||
        !Number.isInteger(limit) ||
        !Number.isInteger(start)
      }
      action={original ? "setList" : "newList"}
      apply={apply}
    >
      <p>
        {t(
          !count && !agenda ? "noCitations" : agenda ? "agendaHint" : "bibHint",
        )}
      </p>
      {original && (
        <label>
          {t("startAt")}
          <input
            type="number"
            min={1}
            value={start}
            onChange={(e) => from(+e.target.value)}
          />
        </label>
      )}
      <label>
        {t("rowsPerSlide")}
        <input
          type="number"
          min={1}
          max={50}
          value={limit}
          onChange={(e) => perPage(+e.target.value)}
        />
      </label>
      {!original && (
        <strong>
          {count} → {total} {t("slideUnits")}
        </strong>
      )}
    </ToolDialog>
  );
}
