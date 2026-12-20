import { useRef, useState, useMemo } from "react";
import { ArrowUp, ArrowDown, Trash2 } from "lucide-react";
import { call } from "../bridge";
import { encodeBytes, importImage, uid, reorder } from "./authoring";
import { IconButton } from "./toolbar";
import type { Obj } from "../engine/plan";

type Fields = {
  obj: Obj;
  assets: Obj;
  change: (patch: Obj) => void;
  add: (files: Obj[]) => void;
  t: (s: string) => string;
  multiple: boolean;
};
export function assetItem(a: Obj) {
  return { id: uid("panel"), assetId: a.id, alt: a.alt || "", caption: "" };
}
const value = (v: number) => Math.round(v * 1000) / 10;
export function Picture({ obj, assets, change, add, t, multiple }: Fields) {
  const files = useRef<HTMLInputElement>(null);
  const crop = obj.crop ?? {},
    x = crop.x ?? 0,
    y = crop.y ?? 0;
  const margins = [
    x,
    1 - (crop.width ?? 1) - x,
    y,
    1 - (crop.height ?? 1) - y,
  ].map((v) => Math.max(0, value(v)));
  const asset = assets[obj.assetId];
  const items: Obj[] = obj.data?.items ?? [];
  const setItems = (items: Obj[]) => change({ data: { ...obj.data, items } });
  return (
    <>
      <input
        hidden
        ref={files}
        type="file"
        accept="image/png,image/jpeg,image/svg+xml,image/gif,image/webp"
        multiple={multiple}
        onChange={async (e) => {
          const list = Array.from(e.currentTarget.files ?? []);
          e.currentTarget.value = "";
          if (list.length) add(await Promise.all(list.map(importImage)));
        }}
      />
      <div className="float inline-buttons">
        <button onClick={() => files.current?.click()}>
          {t(asset && !multiple ? "changeImage" : "imageFiles")}
        </button>
        {asset && !multiple && (
          <span className="file-name">{asset.filename ?? asset.mediaType}</span>
        )}
      </div>
      <p className="hint">{t(multiple ? "figureHint" : "assetHint")}</p>
      {multiple ? (
        <>
          <div className="pair">
            <label>
              {t("columns")}
              <input
                type="number"
                min={1}
                max={12}
                value={obj.data?.columns ?? 2}
                onChange={(e) =>
                  change({ data: { ...obj.data, columns: +e.target.value } })
                }
              />
            </label>
            <label>
              {t("gap")}
              <input
                type="number"
                min={0}
                max={100}
                value={obj.data?.gap ?? 16}
                onChange={(e) =>
                  change({ data: { ...obj.data, gap: +e.target.value } })
                }
              />
            </label>
          </div>
          {items.map((item, i) => (
            <div key={item.id} className="panel-line">
              <b>{String.fromCharCode(65 + i)}</b>
              <input
                aria-label={t("subcaption") + " " + (i + 1)}
                value={item.caption ?? ""}
                placeholder={t("subcaption")}
                onChange={(e) =>
                  setItems(
                    items.map((v, k) =>
                      k === i ? { ...v, caption: e.target.value } : v,
                    ),
                  )
                }
              />
              <div className="float">
                <IconButton
                  label={t("moveBefore")}
                  disabled={!i}
                  onClick={() => setItems(reorder(items, i, i - 1))}
                >
                  <ArrowUp />
                </IconButton>
                <IconButton
                  label={t("moveAfter")}
                  disabled={i === items.length - 1}
                  onClick={() => setItems(reorder(items, i, i + 1))}
                >
                  <ArrowDown />
                </IconButton>
                <IconButton
                  label={t("delete")}
                  onClick={() => setItems(items.filter((_, k) => k !== i))}
                >
                  <Trash2 />
                </IconButton>
              </div>
            </div>
          ))}
        </>
      ) : (
        <>
          <label>
            {t("altText")}
            <input
              value={obj.alt ?? ""}
              onChange={(e) => change({ alt: e.target.value })}
            />
          </label>
          <div className="pair">
            <label>
              {t("fitPicture")}
              <select
                value={obj.fit ?? "contain"}
                onChange={(e) => change({ fit: e.target.value })}
              >
                <option value="contain">{t("contain")}</option>
                <option value="cover">{t("cropCover")}</option>
                <option value="stretch">{t("stretchPicture")}</option>
              </select>
            </label>
            <label>
              {t("mask")}
              <select
                value={obj.mask ?? "none"}
                onChange={(e) => change({ mask: e.target.value })}
              >
                {["none", "rounded", "circle", "diamond"].map((s) => (
                  <option key={s} value={s}>
                    {t(s)}
                  </option>
                ))}
              </select>
            </label>
          </div>
          <strong>{t("crop")}</strong>
          <div className="pair">
            {["cropLeft", "cropRight", "cropTop", "cropBottom"].map((s, i) => (
              <label key={s}>
                {t(s)}
                <input
                  type="number"
                  value={margins[i]}
                  min={0}
                  step={1}
                  max={99 - margins[i ^ 1]}
                  onChange={(e) => {
                    margins[i] = Math.min(
                      99 - margins[i ^ 1],
                      Math.max(0, +e.target.value),
                    );
                    const [l, r, t, b] = margins.map((v) => v / 100);
                    change({
                      crop: { x: l, y: t, width: 1 - l - r, height: 1 - t - b },
                    });
                  }}
                />
              </label>
            ))}
          </div>
          {asset?.mediaType === "image/svg+xml" && (
            <Vector asset={asset} t={t} update={(file) => add([file])} />
          )}
        </>
      )}
      <label>
        {t("caption")}
        <input
          value={obj.caption ?? ""}
          onChange={(e) => change({ caption: e.target.value })}
        />
      </label>
    </>
  );
}

function Vector({
  asset,
  t,
  update,
}: {
  asset: Obj;
  t: Fields["t"];
  update: (asset: Obj) => void;
}) {
  const [selected, select] = useState(0);
  const [source, edit] = useState<string>();
  const [error, problem] = useState("");
  const svg = useMemo(
    () =>
      new TextDecoder().decode(
        Uint8Array.from(atob(asset.data), (c) => c.charCodeAt(0)),
      ),
    [asset.data],
  );
  const doc = new DOMParser().parseFromString(source ?? svg, "image/svg+xml");
  const nodes = Array.from(
    doc.querySelectorAll(
      "g,path,circle,line,rect,ellipse,polygon,polyline,text",
    ),
  );
  const node = nodes[selected];
  const apply = async () => {
    try {
      const next = await call<Obj>(
        "ImportAsset",
        asset.filename ?? "image.svg",
        "image/svg+xml",
        asset.alt ?? "",
        encodeBytes(new TextEncoder().encode(source ?? svg)),
      );
      update(next);
      edit(undefined);
      problem("");
    } catch (e) {
      problem(String(e));
    }
  };
  return (
    <details>
      <summary>{t("svgLayers")}</summary>
      <div className="fields">
        <p className="hint">{t("svgHint")}</p>
        <select value={selected} onChange={(e) => select(+e.target.value)}>
          {nodes.map((n, i) => (
            <option key={i} value={i}>
              {i + 1} · {n.tagName} {n.id}
            </option>
          ))}
        </select>
        {node &&
          [
            "fill",
            "stroke",
            "stroke-width",
            ...(node.tagName === "path"
              ? ["d"]
              : node.hasAttribute("points")
                ? ["points"]
                : []),
            "transform",
          ].map((k) => {
            const value = node.getAttribute(k) ?? "";
            const change = (v: string) => {
              if (v) node.setAttribute(k, v);
              else node.removeAttribute(k);
              edit(new XMLSerializer().serializeToString(doc.documentElement));
            };
            return (
              <label key={k}>
                {k === "d" ? t("svgData") : k}
                {k === "d" || k === "points" ? (
                  <textarea
                    value={value}
                    onChange={(e) => change(e.target.value)}
                  />
                ) : (
                  <input
                    value={value}
                    onChange={(e) => change(e.target.value)}
                  />
                )}
              </label>
            );
          })}
        <label>
          {t("svgSource")}
          <textarea
            value={source ?? svg}
            onChange={(e) => edit(e.target.value)}
          />
        </label>
        <div className="float">
          <button disabled={source === undefined} onClick={apply}>
            {t("apply")} SVG
          </button>
        </div>
        {error && <span className="problem">{error}</span>}
      </div>
    </details>
  );
}
