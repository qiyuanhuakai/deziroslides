import type { Obj } from "./plan";
export type Column = { id: string; title: string; unit?: string };
export type Row = {
  id: string;
  values: Record<string, string | number | null>;
};
export type Dataset = {
  id: string;
  title?: string;
  columns: Column[];
  rows: Row[];
};
// The keys are JSON-encoded ID tuples, not mutable row/series positions.
export type PartMap = Record<string, Obj>;
export type DisplayData = Obj & {
  cellStyle?: Obj;
  headerStyle?: Obj;
  rowStyles?: PartMap;
  columnStyles?: PartMap;
  cellStyles?: PartMap;
  partStyles?: PartMap;
  labelOverrides?: Record<string, string>;
  playback?: {
    startMs?: number;
    endMs?: number;
    muted?: boolean;
    volume?: number;
    loop?: boolean;
  };
  merges?: Merge[];
};
export type Merge = {
  combine?: boolean;
  row: number;
  column: number;
  rows: number;
  cols: number;
};
export function parseCells(source: string, delimiter?: string) {
  const text = source.replace(/^\ufeff/, "").replace(/\r\n?/g, "\n");
  const sep = delimiter || (text.includes("\t") ? "\t" : ",");
  const grid: string[][] = [];
  let row: string[] = [],
    cell = "",
    quoted = false;
  const push = () => {
    row.push(cell);
    cell = "";
  };
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (quoted) {
      if (c !== '"') {
        cell += c;
        continue;
      }
      if (text[i + 1] === '"') {
        i++;
        cell += '"';
        continue;
      }
      quoted = false;
      continue;
    }
    if (!cell && c === '"') quoted = true;
    else if (c === sep) push();
    else if (c === "\n") {
      push();
      grid.push(row);
      row = [];
    } else cell += c;
  }
  if (quoted) throw Error("CSV_QUOTE");
  if (row.length || cell || !grid.length) {
    push();
    grid.push(row);
  }
  return grid;
}
export function datasetFrom(
  grid: string[][],
  id: string,
  before?: Dataset,
): Dataset {
  const n = grid.reduce((n, r) => Math.max(n, r.length), 1);
  const ids = new Set(
    [...(before?.columns ?? []), ...(before?.rows ?? [])].map((v) => v.id),
  );
  const next = (prefix: string, i: number) => {
    let id = prefix + (i + 1);
    while (ids.has(id)) id = prefix + (++i + 1);
    ids.add(id);
    return id;
  };
  const columns = Array.from({ length: n }, (_, i) => ({
    ...before?.columns[i],
    id: before?.columns[i]?.id ?? next("c", i),
    title: grid[0]?.[i] ?? "",
  }));
  const rows = grid.slice(1).map((row, index) => ({
    id: before?.rows[index]?.id ?? next("r", index),
    values: Object.fromEntries(columns.map((col, c) => [col.id, row[c] ?? ""])),
  }));
  return { ...before, id, columns, rows };
}
export function toCells(data: Dataset) {
  return [
    data.columns.map((c) => c.title),
    ...data.rows.map((row) =>
      data.columns.map((c) => String(row.values?.[c.id] ?? "")),
    ),
  ];
}
export function asTSV(data: Dataset) {
  return toCells(data)
    .map((row) =>
      row
        .map((s) =>
          /[\t"\n]/.test(s) ? '"' + s.replaceAll('"', '""') + '"' : s,
        )
        .join("\t"),
    )
    .join("\n");
}
export function cellKey(data: Dataset, r: number, c: number) {
  return JSON.stringify([
    r === 0 ? null : data.rows[r - 1]?.id,
    data.columns[c]?.id,
  ]);
}
export function gridLabel(value: string, style: Obj) {
  if (typeof style.label === "string") return style.label;
  if (
    value.trim() === "" ||
    (style.precision == null && !style.percent && !style.unit)
  )
    return value;
  const input = Number(value);
  if (!Number.isFinite(input)) return value;
  const n = input * (style.percent ? 100 : 1);
  return (
    (style.precision >= 0
      ? n.toFixed(Math.min(12, Math.trunc(style.precision)))
      : String(n)) +
    (style.percent ? "%" : "") +
    (style.unit || "")
  );
}
export function gridStyle(
  data: Dataset,
  cfg: DisplayData,
  r: number,
  c: number,
) {
  const id = data.rows[r - 1]?.id,
    col = data.columns[c]?.id;
  return {
    ...cfg.cellStyle,
    ...(!r ? cfg.headerStyle : null),
    ...cfg.columnStyles?.[col],
    ...(r > 0 ? cfg.rowStyles?.[id] : null),
    ...cfg.cellStyles?.[cellKey(data, r, c)],
  };
}
function formatCell(
  cell: HTMLElement,
  value: string,
  options: Obj,
  style: Obj,
  sanitize?: (s: string) => string,
) {
  if (options.noBorders) cell.style.border = "none";
  if (options.gridColor && !options.threeLine)
    cell.style.borderColor = options.gridColor;
  if (style.color) cell.style.color = style.color;
  if (style.bg) cell.style.backgroundColor = style.bg;
  if (style.fontSize > 0) cell.style.fontSize = style.fontSize + "px";
  if (style.align) cell.style.textAlign = style.align;
  if (typeof style.bold === "boolean")
    cell.style.fontWeight = style.bold ? "700" : "400";
  if (options.paddingX >= 0) cell.style.paddingInline = options.paddingX + "px";
  if (options.paddingY >= 0) cell.style.paddingBlock = options.paddingY + "px";
  const s = cell.style;
  if (style.fontFamily) s.fontFamily = style.fontFamily;
  if (style.fontWeight != null && style.bold == null)
    s.fontWeight = style.fontWeight + "";
  if (style.italic != null) s.fontStyle = style.italic ? "italic" : "normal";
  if (style.underline != null)
    s.textDecoration = style.underline ? "underline" : "none";
  if (style.wrap === false) s.whiteSpace = "pre";
  if (style.verticalAlign)
    s.verticalAlign =
      style.verticalAlign === "center" ? "middle" : style.verticalAlign;
  if (style.paddingX >= 0) s.paddingInline = style.paddingX + "px";
  if (style.paddingY >= 0) s.paddingBlock = style.paddingY + "px";
  for (const side of ["left", "right", "top", "bottom"]) {
    const edge = style.edges?.[side];
    if (!edge) continue;
    const pattern =
      edge.pattern === "dot"
        ? "dotted"
        : edge.pattern === "dash"
          ? "dashed"
          : "solid";
    s.setProperty(
      "border-" + side,
      edge.pattern === "none" || edge.width === 0
        ? "0"
        : Math.min(64, Math.max(0.1, Number(edge.width ?? 1))) +
            "px " +
            pattern +
            " " +
            (edge.color || options.gridColor || "currentColor"),
    );
  }
  if (style.plain === value && style.rich && sanitize) {
    cell.innerHTML = sanitize(style.rich);
    return;
  }
  if (!value.includes("\n") || !style.secondarySize) {
    cell.textContent = value;
    return;
  }
  const [first, ...other] = value.split("\n"),
    desc = document.createElement("div");
  desc.style.fontWeight = "400";
  desc.style.fontSize = style.secondarySize + "px";
  if (style.secondaryColor) desc.style.color = style.secondaryColor;
  desc.textContent = other.join("\n");
  cell.append(first, desc);
}
export function renderTable(
  data: Dataset,
  settings: Obj,
  sanitize?: (s: string) => string,
) {
  const table = document.createElement("table");
  table.className = "data-table" + (settings.threeLine ? " three-line" : "");
  const group = document.createElement("colgroup");
  table.append(group);
  for (const key of ["title", "note", "source"]) {
    const name = settings[key],
      st = settings[key + "Style"] ?? {};
    if (
      !name ||
      settings["show" + key[0].toUpperCase() + key.slice(1)] === false
    )
      continue;
    const cap = document.createElement("caption");
    cap.dataset.part = key;
    cap.style.captionSide = key === "title" ? "top" : "bottom";
    cap.style.fontSize = st.fontSize
      ? st.fontSize + "px"
      : key === "title"
        ? "1.12em"
        : ".8em";
    cap.style.fontWeight = String(
      st.fontWeight ?? (key === "title" ? 650 : 400),
    );
    cap.style.textAlign = st.textAlign || "left";
    cap.style.lineHeight = "1.6";
    if (st.fontFamily) cap.style.fontFamily = st.fontFamily;
    if (st.color) cap.style.color = st.color;
    if (st.italic) cap.style.fontStyle = "italic";
    if (st.underline) cap.style.textDecoration = "underline";
    cap.style.transform =
      "translate(" + Number(st.dx || 0) + "px," + Number(st.dy || 0) + "px)";
    if (st.plain === name && st.rich && sanitize)
      cap.innerHTML = sanitize(st.rich);
    else cap.textContent = name;
    table.insertBefore(cap, group);
  }
  for (let i = 0; i < data.columns.length; i++) {
    const col = document.createElement("col");
    group.append(col);
    if (settings.widths?.[i] > 0) col.style.width = settings.widths[i] + "%";
  }
  const taken = new Set<string>(),
    merges = (settings.merges ?? []) as Merge[];
  const rows = toCells(data);
  for (let r = 0; r < rows.length; r++) {
    if (!r && settings.header === false) continue;
    const row = table.insertRow();
    if (settings.heights?.[r] > 0) row.style.height = settings.heights[r] + "%";
    if (r > 0) row.dataset.item = data.rows[r - 1].id;
    rows[r].forEach((value, c) => {
      if (taken.has(r + "/" + c)) return;
      const cell = document.createElement(!r ? "th" : "td");
      cell.dataset.column = data.columns[c].id;
      row.append(cell);
      const style = gridStyle(data, settings, r, c);
      if (!r && !settings.threeLine && settings.headerColor)
        cell.style.backgroundColor = settings.headerColor;
      if (
        r > 0 &&
        ((settings.bandRows && r % 2 === 0) ||
          (settings.bandColumns && c % 2 === 1))
      )
        cell.style.backgroundColor = settings.bandColor || "#7299d226";
      value = gridLabel(value, style);
      const merged = merges.find((m) => m.row === r && m.column === c);
      if (merged) {
        cell.rowSpan = Math.min(merged.rows, rows.length - r);
        cell.colSpan = Math.min(merged.cols, data.columns.length - c);
        const parts: string[] = [];
        for (let i = r; i < r + cell.rowSpan; i++) {
          for (let j = c; j < c + cell.colSpan; j++) {
            const text = gridLabel(rows[i][j], gridStyle(data, settings, i, j));
            if (text) parts.push(text);
            taken.add(i + "/" + j);
          }
        }
        if (merged.combine) value = parts.join("\n");
      }
      formatCell(cell, value, settings, style, sanitize);
      if (settings.emphasis?.includes(data.rows[r - 1]?.id))
        cell.classList.add("emphasized");
    });
  }
  return table;
}
