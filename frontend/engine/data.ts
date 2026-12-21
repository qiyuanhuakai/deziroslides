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
export type Merge = { row: number; column: number; rows: number; cols: number };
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
function formatCell(
  cell: HTMLElement,
  value: string,
  options: Obj,
  style: Obj,
) {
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
export function renderTable(data: Dataset, settings: Obj) {
  const table = document.createElement("table");
  table.className = "data-table" + (settings.threeLine ? " three-line" : "");
  const group = document.createElement("colgroup");
  table.append(group);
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
    if (r > 0) row.dataset.item = data.rows[r - 1].id;
    rows[r].forEach((value, c) => {
      if (taken.has(r + "/" + c)) return;
      const cell = document.createElement(!r ? "th" : "td");
      cell.dataset.column = data.columns[c].id;
      row.append(cell);
      formatCell(
        cell,
        value,
        settings,
        settings.cellStyles?.[cellKey(data, r, c)] ?? {},
      );
      const merged = merges.find((m) => m.row === r && m.column === c);
      if (merged) {
        cell.rowSpan = Math.min(merged.rows, rows.length - r);
        cell.colSpan = Math.min(merged.cols, data.columns.length - c);
        for (let i = r; i < r + cell.rowSpan; i++)
          for (let j = c; j < c + cell.colSpan; j++) taken.add(i + "/" + j);
      }
      if (settings.emphasis?.includes(data.rows[r - 1]?.id))
        cell.classList.add("emphasized");
    });
  }
  return table;
}
