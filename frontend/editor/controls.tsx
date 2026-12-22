import { useId } from "react";
import { fontUnits } from "./fontUnits";
import type { Obj } from "../engine/plan";
import { colorHex } from "./toolbar";
export type Translate = (key: string) => string;
export function Field({
  label,
  value,
  change,
  type = "text",
  min,
  max,
  step,
  placeholder,
  disabled,
  list,
}: {
  label: string;
  value: any;
  change: (value: any) => void;
  type?: string;
  min?: number;
  max?: number;
  step?: number;
  placeholder?: string;
  disabled?: boolean;
  list?: string[];
}) {
  const id = useId();
  return (
    <label>
      {label}
      <input
        type={type}
        min={min}
        max={max}
        step={step ?? (type === "number" ? "any" : undefined)}
        value={type === "color" ? colorHex(value) : (value ?? "")}
        disabled={disabled}
        list={list ? id : undefined}
        placeholder={placeholder}
        onChange={(e) =>
          change(
            type === "number" && e.target.value !== ""
              ? Number(e.target.value)
              : e.target.value,
          )
        }
      />
      {list && (
        <datalist id={id}>
          {list.map((v) => (
            <option key={v} value={v} />
          ))}
        </datalist>
      )}
    </label>
  );
}
export function Pick({
  label,
  value,
  options,
  change,
  disabled,
}: {
  label: string;
  value?: string;
  options: ([string, string] | string)[];
  change: (id: string) => void;
  disabled?: boolean;
}) {
  return (
    <label>
      {label}
      <select
        value={value ?? ""}
        disabled={disabled}
        onChange={(e) => change(e.target.value)}
      >
        {options.map((option) => {
          const [key, title] =
            typeof option === "string" ? [option, option] : option;
          return (
            <option key={key} value={key}>
              {title}
            </option>
          );
        })}
      </select>
    </label>
  );
}
export const options = (t: Translate, keys: string[], prefix = "") =>
  keys.map((k) => [k, t(prefix + k)] as [string, string]);
export function items(
  list: Obj[] = [],
  label: (o: Obj) => string = (o) => o.title || o.name || o.id,
) {
  return list.map((o) => [o.id, label(o)] as [string, string]);
}
export function FontSizeField({
  label,
  preference,
  value,
  change,
  max,
  placeholder,
}: {
  label: string;
  preference?: string;
  value?: number | "";
  change: (n: number | "") => void;
  max?: number;
  placeholder?: string;
}) {
  const { unit, fromPx, toPx } = fontUnits(preference);
  return (
    <Field
      type="number"
      label={label + " (" + unit + ")"}
      min={fromPx(1)}
      max={max === undefined ? undefined : fromPx(max)}
      value={value == null || value === "" ? "" : fromPx(value)}
      change={(n) => change(n === "" ? "" : toPx(n))}
      placeholder={placeholder}
    />
  );
}
export function Numeric({
  label,
  value,
  change,
  min,
  max,
  step,
  placeholder,
}: {
  label: string;
  value: any;
  change: (value: number) => void;
  min?: number;
  max?: number;
  step?: number;
  placeholder?: string;
}) {
  return (
    <Field
      type="number"
      {...{ label, value, change, min, max, step, placeholder }}
    />
  );
}
