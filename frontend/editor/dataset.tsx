import { useState, type ClipboardEvent } from "react";
import {
  ArrowUp,
  ArrowDown,
  Plus,
  Minus,
  TableColumnsSplit,
  TableRowsSplit,
} from "lucide-react";
import {
  type Dataset,
  type Merge,
  toCells,
  datasetFrom,
  parseCells,
  cellKey,
} from "../engine/data";
import type { Obj } from "../engine/plan";
import { IconButton } from "./toolbar";
import { uid, reorder } from "./authoring";
import { Field, Pick, FontSizeField } from "./controls";

export function Check({
  label,
  value,
  change,
}: {
  label: string;
  value: boolean;
  change: (x: boolean) => void;
}) {
  return (
    <label className="check">
      <input
        type="checkbox"
        checked={!!value}
        onChange={(e) => change(e.target.checked)}
      />
      {label}
    </label>
  );
}
export function Sheet({
  fontUnit,
  kind,
  t,
  sources,
  data,
  config,
  setData,
  update,
}: {
  fontUnit?: string;
  kind: string;
  t: (k: string) => string;
  sources: Dataset[];
  data: Dataset;
  config: Obj;
  setData: (x: Dataset) => void;
  update: (x: Obj) => void;
}) {
  const [current, choose] = useState<[number, number]>([1, 0]),
    [start, anchor] = useState<[number, number]>([1, 0]);
  const [pasteError, show] = useState(false);
  const rows = toCells(data),
    columns = data.columns;
  const cell = (r: number, c: number) => [
    Math.max(0, Math.min(rows.length - 1, r)),
    Math.max(0, Math.min(columns.length - 1, c)),
  ];
  const [r, c] = cell(...current),
    [r0, c0] = cell(...start);
  const region = {
    row: Math.min(r, r0),
    column: Math.min(c, c0),
    rows: 1 + Math.abs(r - r0),
    cols: 1 + Math.abs(c - c0),
  };
  const inRange = (i: number, j: number) =>
    i >= region.row &&
    j >= region.column &&
    i < region.row + region.rows &&
    j < region.column + region.cols;
  const select = (r: number, c: number, extend = false) => {
    choose([r, c]);
    if (!extend) anchor([r, c]);
  };
  function change(i: number, j: number, value: string) {
    rows[i][j] = value;
    setData(datasetFrom(rows, data.id, data));
  }
  const format = config.cellStyles?.[cellKey(data, r, c)] ?? {};
  function formatCells(attrs?: Obj) {
    const cellStyles = { ...config.cellStyles };
    for (let i = region.row; i < region.row + region.rows; i++)
      for (let j = region.column; j < region.column + region.cols; j++) {
        const id = cellKey(data, i, j);
        if (attrs) cellStyles[id] = { ...cellStyles[id], ...attrs };
        else delete cellStyles[id];
      }
    update({ cellStyles });
  }
  const setCol = (index: number, patch: Obj) =>
    setData({
      ...data,
      columns: columns.map((col, j) =>
        j === index ? { ...col, ...patch } : col,
      ),
    });
  const series: string[] = config.series ?? columns.slice(1).map((v) => v.id);
  function useSource(dataset: Dataset) {
    setData(dataset);
    select(1, 0);
    update({
      x: dataset.columns[0].id,
      series: dataset.columns.slice(1).map((x) => x.id),
      merges: [],
      widths: [],
    });
  }
  const paste = (e: ClipboardEvent<HTMLInputElement>, i: number, j: number) => {
    const value = e.clipboardData.getData("text/plain");
    if (!/[\n\t,]/.test(value)) return;
    e.preventDefault();
    try {
      const matrix = parseCells(value);
      for (let a = 0; a < matrix.length; a++) {
        if (!rows[i + a]) rows[i + a] = [];
        for (let b = 0; b < matrix[a].length; b++)
          rows[i + a][j + b] = matrix[a][b];
      }
      const next = datasetFrom(rows, data.id, data);
      setData(next);
      show(false);
    } catch {
      show(true);
    }
  };
  const merges = (config.merges ?? []) as Merge[];
  const others = merges.filter(
    (m) =>
      m.row >= region.row + region.rows ||
      m.row + m.rows <= region.row ||
      m.column >= region.column + region.cols ||
      m.column + m.cols <= region.column,
  );
  function addRow() {
    const ix = Math.min(data.rows.length, r);
    const rows = [...data.rows];
    rows.splice(ix, 0, { id: uid("row"), values: {} });
    setData({ ...data, rows });
    select(ix + 1, 0);
    update({ merges: [] });
  }
  function removeRow() {
    setData({ ...data, rows: data.rows.filter((_, i) => i !== r - 1) });
    select(Math.min(data.rows.length - 1, r), 0);
    update({ merges: [] });
  }
  function addColumn() {
    const col = {
      id: uid("col"),
      title: t("dataValue") + " " + (columns.length + 1),
    };
    setData({ ...data, columns: [...columns, col] });
    select(0, columns.length);
    update({ series: [...series, col.id] });
  }
  function removeColumn() {
    const cols = columns.filter((_, i) => i !== c),
      del = columns[c].id;
    const rows = data.rows.map((row) => {
      const values = { ...row.values };
      delete values[del];
      return { ...row, values };
    });
    setData({ ...data, rows, columns: cols });
    select(0, 0);
    update({
      merges: [],
      widths: [],
      x: del === config.x ? cols[0]?.id : config.x,
      series: series.filter((id) => id !== del),
    });
  }
  function moveRow(to: number) {
    setData({ ...data, rows: reorder(data.rows, r - 1, to - 1) });
    select(to, c);
    update({ merges: [] });
  }
  return (
    <>
      <div className="pair">
        <label>
          {t("fromExisting")}
          <select
            value={data.id}
            onChange={(e) => {
              const src = sources.find((x) => x.id === e.target.value);
              useSource(
                src ? structuredClone(src) : { ...data, id: uid("data") },
              );
            }}
          >
            {!sources.some((x) => x.id === data.id) && (
              <option value={data.id}>{t("createData")}</option>
            )}
            {sources.map((x) => (
              <option key={x.id} value={x.id}>
                {x.title || x.id}
              </option>
            ))}
            {sources.some((x) => x.id === data.id) && (
              <option value="">{t("createData")}</option>
            )}
          </select>
        </label>
        <label>
          {t("datasetName")}
          <input
            value={data.title ?? ""}
            onChange={(e) => setData({ ...data, title: e.target.value })}
          />
        </label>
      </div>
      {sources.some((x) => x.id === data.id) && (
        <p className="hint">{t("seriesHint")}</p>
      )}
      <div className="float inline-buttons">
        <IconButton label={t("addRow")} onClick={addRow}>
          <Plus />
        </IconButton>
        <IconButton
          label={t("removeRow")}
          onClick={removeRow}
          disabled={r === 0 || data.rows.length < 2}
        >
          <Minus />
        </IconButton>
        <IconButton label={t("addColumn")} onClick={addColumn}>
          <TableColumnsSplit />
        </IconButton>
        <IconButton
          label={t("removeColumn")}
          onClick={removeColumn}
          disabled={columns.length < 2}
        >
          <TableRowsSplit />
        </IconButton>
        <IconButton
          label={t("moveBefore")}
          disabled={r <= 1}
          onClick={() => moveRow(r - 1)}
        >
          <ArrowUp />
        </IconButton>
        <IconButton
          label={t("moveAfter")}
          disabled={!r || r >= data.rows.length}
          onClick={() => moveRow(r + 1)}
        >
          <ArrowDown />
        </IconButton>
        {kind === "table" && (
          <>
            <button
              disabled={r === r0 && c === c0}
              onClick={() => update({ merges: [...others, region] })}
            >
              {t("mergeCells")}
            </button>
            <button
              disabled={others.length === merges.length}
              onClick={() => update({ merges: others })}
            >
              {t("splitCell")}
            </button>
          </>
        )}
      </div>
      <div className="grid-input">
        <table>
          <tbody>
            {rows.map((cells, i) => (
              <tr key={i ? data.rows[i - 1].id : "heading"}>
                <th>{i || "#"}</th>
                {cells.map((value, j) => (
                  <td
                    key={columns[j].id}
                    className={inRange(i, j) ? "marked" : ""}
                  >
                    <input
                      value={value}
                      aria-label={String.fromCharCode(65 + j) + i}
                      onChange={(e) => change(i, j, e.target.value)}
                      onPaste={(e) => paste(e, i, j)}
                      onPointerDown={(e) => {
                        select(i, j, e.shiftKey);
                        if (e.shiftKey) e.preventDefault();
                      }}
                      onFocus={(e) => {
                        if (!e.target.matches(":active")) select(i, j);
                        e.target.select();
                      }}
                      onKeyDown={(e) => {
                        if (!e.nativeEvent.isComposing && e.key === "Enter") {
                          e.preventDefault();
                          const next =
                            e.currentTarget.closest("tr")?.nextElementSibling;
                          next?.querySelectorAll("input")[j]?.focus();
                        }
                      }}
                    />
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {pasteError && <span className="problem">{t("csvError")}</span>}
      <p className="hint">
        {t("dataInput")}
        {kind === "table" ? " · " + t("selectRange") : ""}
      </p>
      {kind === "table" ? (
        <>
          <div className="pair">
            <Check
              label={t("threeLine")}
              value={config.threeLine}
              change={(threeLine) => update({ threeLine })}
            />
            <Check
              label={t("headerRow")}
              value={config.header !== false}
              change={(header) => update({ header })}
            />
          </div>
          <label>
            {t("columnWidth")} · {columns[c]?.title}
            <input
              type="number"
              min={1}
              max={100}
              value={config.widths?.[c] ?? ""}
              onChange={(e) => {
                const widths = Array.from(
                  { length: columns.length },
                  (_, i) => config.widths?.[i] ?? null,
                );
                widths[c] = e.target.value ? +e.target.value : null;
                update({ widths });
              }}
            />
          </label>
          <details>
            <summary>
              {t("cellFormat")} · {String.fromCharCode(65 + c)}
              {r}
            </summary>
            <div className="fields">
              <label>
                {t("cellWrap")}
                <textarea
                  rows={2}
                  value={rows[r]?.[c] ?? ""}
                  onChange={(e) => change(r, c, e.target.value)}
                />
              </label>
              <div className="pair">
                <Field
                  type="color"
                  label={t("cellInk")}
                  value={format.color || "#17223b"}
                  change={(color) => formatCells({ color })}
                />
                <Field
                  type="color"
                  label={t("cellFill")}
                  value={format.bg || "#ffffff"}
                  change={(bg) => formatCells({ bg })}
                />
              </div>
              <div className="pair">
                <FontSizeField
                  preference={fontUnit}
                  label={t("fontSize")}
                  max={200}
                  value={format.fontSize}
                  change={(fontSize) => formatCells({ fontSize })}
                />
                <FontSizeField
                  preference={fontUnit}
                  label={t("cellSubtitle")}
                  max={200}
                  value={format.secondarySize}
                  change={(secondarySize) => formatCells({ secondarySize })}
                />
              </div>
              <div className="pair">
                <Pick
                  label={t("cellAlign")}
                  options={["left", "center", "right"].map((k) => [
                    k,
                    t("cell-" + k),
                  ])}
                  value={format.align ?? "left"}
                  change={(align) => formatCells({ align })}
                />
                <Check
                  label={t("bold")}
                  value={format.bold ?? !r}
                  change={(bold) => formatCells({ bold })}
                />
              </div>
              <div className="panel-line">
                <Field
                  type="color"
                  label={t("tableLineColor")}
                  value={config.gridColor || "#a4abb8"}
                  change={(gridColor) => update({ gridColor })}
                />
                <button onClick={() => formatCells()}>{t("reset")}</button>
              </div>
            </div>
          </details>
        </>
      ) : (
        <>
          <div className="pair">
            <label>
              {t("chartType")}
              <select
                value={config.chartType ?? "bar"}
                onChange={(e) => update({ chartType: e.target.value })}
              >
                {["bar", "line", "scatter", "pie"].map((k) => (
                  <option key={k} value={k}>
                    {t(k)}
                  </option>
                ))}
              </select>
            </label>
            <label>
              {t("horizontal")}
              <select
                value={config.x ?? columns[0].id}
                onChange={(e) => update({ x: e.target.value })}
              >
                {columns.map((col) => (
                  <option key={col.id} value={col.id}>
                    {col.title}
                  </option>
                ))}
              </select>
            </label>
          </div>
          <strong>{t("series")}</strong>
          {columns.map((col, i) => (
            <div className="pair" key={col.id}>
              <Check
                label={col.title}
                value={series.includes(col.id)}
                change={(v) =>
                  update({
                    series: v
                      ? config.chartType === "pie"
                        ? [col.id]
                        : [...series, col.id]
                      : series.filter((x) => x !== col.id),
                  })
                }
              />
              <input
                value={col.unit ?? ""}
                placeholder={t("units")}
                aria-label={col.title + " " + t("units")}
                onChange={(e) => setCol(i, { unit: e.target.value })}
              />
            </div>
          ))}
          <div className="pair">
            <Check
              label={t("showLegend")}
              value={config.legend !== false}
              change={(legend) => update({ legend })}
            />
            <Check
              label={t("showValues")}
              value={config.values}
              change={(values) => update({ values })}
            />
          </div>
          {r > 0 && (
            <label>
              {t("color")} · {rows[r][0]}
              <input
                type="color"
                value={config.colors?.[data.rows[r - 1].id] ?? "#2455b5"}
                onChange={(e) =>
                  update({
                    colors: {
                      ...config.colors,
                      [data.rows[r - 1].id]: e.target.value,
                    },
                  })
                }
              />
            </label>
          )}
        </>
      )}
    </>
  );
}
