import type { Obj } from "./plan";

// Expressions are data. The only lookups allowed here are own properties of
// the supplied snapshot, identified by stable variable, row and binding IDs.
export const own = (o: unknown, key: string) =>
  o != null && Object.prototype.hasOwnProperty.call(o, key);
export const get = (o: Obj | undefined, key: string) =>
  own(o, key) ? o![key] : undefined;
export const dict = <T = any>(): Record<string, T> => Object.create(null);
export const finite = (v: unknown): v is number =>
  typeof v === "number" && Number.isFinite(v);
export type Value = number | boolean | string | string[];
export type Context = {
  vars: Obj;
  shared?: Obj;
  input?: Obj;
  tables?: Obj;
  ref?: (id: string) => Value;
};
export function fail(reason: string): never {
  throw new Error(reason);
}
function checked(v: any): Value {
  if (
    finite(v) ||
    typeof v === "boolean" ||
    (typeof v === "string" && v.length <= 65536)
  )
    return v;
  if (
    Array.isArray(v) &&
    v.length <= 4096 &&
    v.every((x) => typeof x === "string")
  )
    return v;
  return fail(v == null ? "MISSING_VALUE" : "INVALID_VALUE");
}
export function valueFor(def: Obj, v: any): Value {
  if (!def) fail("DANGLING_VARIABLE");
  checked(v);
  switch (def.type) {
    case "enum":
      if (typeof v === "string" && def.options.includes(v)) return v;
      break;
    case "ids":
      if (Array.isArray(v)) return [...new Set<string>(v)];
      break;
    case "boolean":
    case "string":
    case "number":
      if (typeof v === def.type) return v;
  }
  return fail("VARIABLE_TYPE");
}
export function initial(def: Obj): Value {
  return valueFor(
    def,
    def.initial ??
      def.default ??
      (def.type === "number"
        ? 0
        : def.type === "boolean"
          ? false
          : def.type === "ids"
            ? []
            : def.type === "enum"
              ? def.options[0]
              : ""),
  );
}
function numeric(v: Value): number {
  if (finite(v)) return v;
  if (typeof v === "string" && v.trim() !== "" && finite(Number(v)))
    return Number(v);
  return fail("INVALID_NUMBER");
}
export function evaluate(expr: any, ctx: Context): Value {
  let budget = 2048;
  function read(x: any, depth = 0): Value {
    if (depth > 48 || --budget < 0) fail("EXPRESSION_LIMIT");
    if (!x || Array.isArray(x) || typeof x !== "object") return checked(x);
    const nested = (v: any) => read(v, depth + 1);
    if (!x.op) {
      if (own(x, "var"))
        return checked(get(ctx.vars, x.var) ?? get(ctx.shared, x.var));
      if (own(x, "ref")) return checked(ctx.ref?.(x.ref));
      if (own(x, "input")) return checked(get(ctx.input, x.input));
      if (own(x, "datasetId")) {
        const row = get(ctx.tables, x.datasetId)?.rows?.find(
          (r: Obj) => r.id === x.rowId,
        );
        return checked(get(row?.values, x.columnId));
      }
      if (own(x, "literal")) return checked(x.literal);
      return fail("INVALID_EXPRESSION");
    }
    const args: any[] =
      x.args ?? (own(x, "var") ? [{ var: x.var }, x.value] : []);
    const a = () => nested(args[0]),
      b = () => nested(args[1]);
    const left = () => numeric(a()),
      right = () => numeric(b());
    switch (x.op) {
      case "eq":
      case "ne": {
        const l = a(),
          r = b(),
          same =
            Array.isArray(l) && Array.isArray(r)
              ? l.length === r.length && l.every((v) => r.includes(v))
              : l === r;
        return x.op === "eq" ? same : !same;
      }
      case "gt":
        return left() > right();
      case "gte":
        return left() >= right();
      case "lt":
        return left() < right();
      case "lte":
        return left() <= right();
      case "not":
        return !a();
      case "and":
        return args.every((v) => !!nested(v));
      case "or":
        return args.some((v) => !!nested(v));
      case "if":
        return a() ? b() : nested(args[2]);
      case "add":
        return checked(left() + right());
      case "sub":
        return checked(left() - right());
      case "mul":
        return checked(left() * right());
      case "div": {
        const d = right();
        if (d === 0) fail("DIVIDE_BY_ZERO");
        return checked(left() / d);
      }
      case "min":
        return Math.min(left(), right());
      case "max":
        return Math.max(left(), right());
      case "contains": {
        const set = a(),
          member = b();
        return (
          Array.isArray(set) &&
          typeof member === "string" &&
          set.includes(member)
        );
      }
      case "count": {
        const set = a();
        return Array.isArray(set) ? set.length : fail("INVALID_VALUE");
      }
      case "concat": {
        let text = "";
        for (const arg of args) {
          text += String(nested(arg));
          if (text.length > 65536) fail("EXPRESSION_LIMIT");
        }
        return text;
      }
      default:
        return fail("INVALID_OPERATOR");
    }
  }
  return read(expr);
}

export const bindingKey = (b: Obj) =>
  b.targetId +
  "." +
  b.property +
  (b.property === "data" ? "." + b.rowId + "." + b.columnId : "");
export function resolveBindings(scene: Obj, ctx: Context, issues: string[]) {
  const rules = dict<Obj>(),
    out = dict<Value>(),
    stack = new Set<string>();
  for (const b of scene.bindings ?? []) rules[bindingKey(b)] = b;
  function ref(key: string): Value {
    if (own(out, key)) return out[key];
    if (stack.has(key) || stack.size >= 128) return fail("BINDING_CYCLE");
    const b = rules[key];
    if (!b) return fail("MISSING_VALUE");
    stack.add(key);
    try {
      out[key] = evaluate(b.expr, { ...ctx, ref });
    } catch (e) {
      issues.push((e as Error).message + " " + key);
      const k = b.property;
      const fallback =
        k === "visible"
          ? false
          : k === "text" || k === "content" || k === "target"
            ? ""
            : k.startsWith("style.") &&
                ![
                  "style.strokeWidth",
                  "style.fontSize",
                  "style.radius",
                ].includes(k)
              ? "#333333"
              : 0;
      out[key] = checked(b.fallback ?? fallback);
    }
    stack.delete(key);
    return out[key];
  }
  for (const key of Object.keys(rules)) ref(key);
  return out;
}
