import { ArrowUp, ArrowDown, Plus, Trash2 } from "lucide-react";
import type { Obj } from "../engine/plan";
import { bindingKey } from "../engine/expressions";
import { Pick, Field, items, options, type Translate } from "./controls";
import { Check } from "./dataset";
import { IconButton } from "./toolbar";
import { definitions, reorder } from "./authoring";
import { shortName } from "./children";

export function EntryBar({
  rows,
  i,
  choose,
  save,
  create,
  label,
  t,
  name = shortName,
  ordered = false,
}: {
  rows: Obj[];
  i: number;
  choose: (n: number) => void;
  save: (rows: Obj[]) => void;
  create?: () => Obj;
  label: string;
  t: Translate;
  name?: (o: Obj) => string;
  ordered?: boolean;
}) {
  const move = (dir: number) => {
    save(reorder(rows, i, i + dir));
    choose(i + dir);
  };
  return (
    <div className="panel-line entry-select">
      {!!rows.length && (
        <Pick
          label={label}
          value={String(i)}
          change={(v) => choose(Number(v))}
          options={rows.map((o, n) => [String(n), n + 1 + " · " + name(o)])}
        />
      )}
      <div className="float">
        {create && (
          <IconButton
            label={t("add") + " · " + label}
            onClick={() => {
              save([...rows, create()]);
              choose(rows.length);
            }}
          >
            <Plus />
          </IconButton>
        )}
        {ordered && rows.length > 1 && (
          <>
            <IconButton
              label={t("up")}
              disabled={i <= 0}
              onClick={() => move(-1)}
            >
              <ArrowUp />
            </IconButton>
            <IconButton
              label={t("down")}
              disabled={i >= rows.length - 1}
              onClick={() => move(1)}
            >
              <ArrowDown />
            </IconButton>
          </>
        )}
        {!!rows.length && (
          <IconButton
            label={t("delete") + " · " + label}
            onClick={() => {
              save(rows.filter((_, n) => n !== i));
              choose(Math.max(0, i - 1));
            }}
          >
            <Trash2 />
          </IconButton>
        )}
      </div>
    </div>
  );
}
export const replaceRow = (rows: Obj[], i: number, patch: Obj) =>
  rows.map((o, n) => (n === i ? { ...o, ...patch } : o));
export const variableList = (doc: Obj) =>
  [...(doc.variables ?? []), ...(doc.scene.variables ?? [])] as Obj[];

export function IdList({
  rows,
  value,
  change,
}: {
  rows: Obj[];
  value: string[];
  change: (v: string[]) => void;
}) {
  return (
    <div className="choice-set">
      {rows.map((o) => (
        <Check
          key={o.id}
          label={shortName(o)}
          value={value.includes(o.id)}
          change={(pick) =>
            change(pick ? [...value, o.id] : value.filter((k) => k !== o.id))
          }
        />
      ))}
    </div>
  );
}

export function direct(type: string, def?: Obj) {
  switch (type) {
    case "ids":
      return [];
    case "boolean":
      return true;
    case "number":
      return 0;
    case "enum":
      return def?.options?.[0] ?? "";
    default:
      return "";
  }
}
export function Constant({
  type,
  value,
  def,
  label,
  change,
  doc,
  t,
}: {
  type: string;
  value: any;
  def?: Obj;
  label: string;
  change: (next: any) => void;
  doc: Obj;
  t: Translate;
}) {
  if (type === "boolean")
    return <Check label={label} value={!!value} change={change} />;
  if (type === "enum")
    return (
      <Pick
        label={label}
        value={value}
        options={def?.options ?? []}
        change={change}
      />
    );
  if (type === "target")
    return (
      <Pick
        label={label}
        value={value}
        options={[
          ["", t("chooseTarget")],
          ...items(
            definitions(doc.scene).filter((o) => o.type !== "edge"),
            shortName,
          ),
        ]}
        change={change}
      />
    );
  if (type === "ids")
    return (
      <div className="fields">
        <span>{label}</span>
        <IdList
          rows={definitions(doc.scene)}
          value={Array.isArray(value) ? value : []}
          change={change}
        />
      </div>
    );
  return (
    <Field
      label={label}
      type={type === "number" ? "number" : "text"}
      value={value}
      change={change}
    />
  );
}

export function Cell({
  table,
  v,
  change,
  t,
}: {
  table?: Obj;
  v: Obj;
  change: (p: Obj) => void;
  t: Translate;
}) {
  if (!table) return null;
  return (
    <div className="pair">
      <Pick
        label={t("fieldRow")}
        options={items(table.rows, (r) =>
          String(r.values?.[table.columns[0]?.id] || r.id),
        )}
        value={v.rowId}
        change={(rowId) => change({ rowId })}
      />
      <Pick
        label={t("fieldColumn")}
        options={items(table.columns)}
        value={v.columnId}
        change={(columnId) => change({ columnId })}
      />
    </div>
  );
}
export const cell = (d?: Obj) => ({
  datasetId: d?.id,
  rowId: d?.rows?.[0]?.id,
  columnId: d?.columns?.[0]?.id,
});
const symbols: Record<string, string> = {
  eq: "=",
  ne: "≠",
  gt: ">",
  gte: "≥",
  lt: "<",
  lte: "≤",
  add: "+",
  sub: "−",
  mul: "×",
  div: "÷",
  min: "min",
  max: "max",
};
const operators = [
  ...Object.keys(symbols),
  "and",
  "or",
  "not",
  "if",
  "contains",
  "count",
  "concat",
];
function source(v: any) {
  if (!v || typeof v !== "object" || Array.isArray(v)) return "direct";
  return v.op
    ? "calc"
    : v.var
      ? "variable"
      : v.datasetId
        ? "cell"
        : v.ref
          ? "binding"
          : v.input
            ? "input"
            : "literal";
}
export function Expression({
  doc,
  t,
  label,
  value,
  change,
  def,
  depth = 0,
  inputs = true,
}: {
  doc: Obj;
  t: Translate;
  label: string;
  value: any;
  change: (v: any) => void;
  def?: Obj;
  depth?: number;
  inputs?: boolean;
}) {
  const kind = source(value);
  const vars = variableList(doc),
    bindings: Obj[] = doc.scene.bindings ?? [],
    data: Obj[] = (doc.datasets ?? []).filter(
      (s: Obj) => s.columns?.length && s.rows?.length,
    );
  const available = [
    "direct",
    ...(vars.length ? ["variable"] : []),
    ...(data.length ? ["cell"] : []),
    ...(bindings.length ? ["binding"] : []),
    ...(inputs ? ["input"] : []),
    ...(depth < 4 ? ["calc"] : []),
  ];
  if (!available.includes(kind)) available.push(kind);
  const autoType = (v: any) =>
    Array.isArray(v) ? "ids" : v == null ? "string" : typeof v;
  const type = def?.type ?? autoType(value);
  const literal = value?.literal ?? value;
  const start = (name: string) => {
    switch (name) {
      case "variable":
        return { var: vars[0]?.id };
      case "cell":
        return cell(data[0]);
      case "binding":
        return { ref: bindingKey(bindings[0]) };
      case "input":
        return { input: "value" };
      case "calc": {
        const first = vars.length ? { var: vars[0].id } : 0;
        return { op: def?.type === "boolean" ? "eq" : "add", args: [first, 1] };
      }
      default:
        return direct(def?.type ?? "string", def);
    }
  };
  const args: any[] =
    value?.args ?? (value?.var ? [{ var: value.var }, value.value] : []);
  const setOp = (op: string) => {
    const n = op === "if" ? 3 : ["count", "not"].includes(op) ? 1 : 2;
    change({
      op,
      args: Array.from(
        { length: n },
        (_, i) => args[i] ?? (op === "if" ? i === 0 : 0),
      ),
    });
  };
  return (
    <div className={"fields expression expr-" + kind}>
      <div className="panel-line">
        <Pick
          label={label}
          value={kind}
          options={options(t, available, "exp_")}
          change={(k) => change(start(k))}
        />
        {["direct", "literal"].includes(kind) && !def && (
          <Pick
            label={t("variableType")}
            value={autoType(literal)}
            options={options(t, ["string", "number", "boolean", "ids"], "v_")}
            change={(k) => change(direct(k))}
          />
        )}
        {kind === "variable" && (
          <Pick
            label={t("chooseVariable")}
            value={value.var}
            options={items(vars)}
            change={(id) => change({ var: id })}
          />
        )}
        {kind === "input" && (
          <Pick
            label={t("takeValue")}
            value={value.input}
            options={[
              "elementId",
              "selection",
              "viewId",
              "key",
              "x",
              "y",
              "dx",
              "dy",
              "value",
            ]}
            change={(input) => change({ input })}
          />
        )}
        {kind === "binding" && (
          <Pick
            label={t("bindingGroup")}
            value={value.ref}
            options={bindings.map((b) => bindingKey(b))}
            change={(ref) => change({ ref })}
          />
        )}
        {kind === "cell" && (
          <Pick
            label={t("fieldTable")}
            value={value.datasetId}
            options={items(data)}
            change={(key) => change(cell(data.find((d) => d.id === key)))}
          />
        )}
        {kind === "calc" && (
          <Pick
            label={t("exprOp")}
            value={value.op}
            options={operators.map((k) => [
              k,
              symbols[k] ?? t("operator_" + k),
            ])}
            change={setOp}
          />
        )}
      </div>
      {["direct", "literal"].includes(kind) && (
        <Constant
          type={def?.type ?? autoType(literal)}
          def={def}
          value={literal}
          label={t("takeValue")}
          change={change}
          doc={doc}
          t={t}
        />
      )}
      {kind === "cell" && (
        <Cell
          table={data.find((d) => d.id === value.datasetId)}
          v={value}
          change={(v) => change({ ...value, ...v })}
          t={t}
        />
      )}
      {kind === "calc" &&
        args.map((a, i) => (
          <Expression
            key={i}
            doc={doc}
            t={t}
            value={a}
            label={
              value.op === "if"
                ? t(["exprCondition", "exprTrue", "exprFalse"][i])
                : t(i ? "operandB" : "operandA")
            }
            depth={depth + 1}
            inputs={inputs}
            change={(v) =>
              change({
                op: value.op,
                args: args.map((x, n) => (n === i ? v : x)),
              })
            }
          />
        ))}
    </div>
  );
}
