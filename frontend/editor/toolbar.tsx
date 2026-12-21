import type { ReactNode } from "react";

// Paint comes from the desktop ToolbarAppearance on the containing workspace.
export function IconButton({
  label,
  shortcut,
  active,
  expanded,
  disabled,
  onClick,
  children,
}: {
  label: string;
  shortcut?: string;
  active?: boolean;
  expanded?: boolean;
  disabled?: boolean;
  onClick: (event: React.MouseEvent<HTMLButtonElement>) => void;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      className="tool"
      aria-label={label}
      title={shortcut ? label + "  " + shortcut : label}
      aria-pressed={active}
      aria-expanded={expanded}
      disabled={disabled}
      onClick={onClick}
    >
      {children}
    </button>
  );
}

export function colorHex(value: unknown) {
  if (typeof value !== "string") return "#182338";
  if (/^#[a-f0-9]{3,4}$/i.test(value))
    return (
      "#" +
      value
        .slice(1, 4)
        .split("")
        .map((c) => c + c)
        .join("")
    );
  if (/^#[a-f0-9]{6}([a-f0-9]{2})?$/i.test(value)) return value.slice(0, 7);
  const rgb = value.match(/^rgba?\((\d+),\s*(\d+),\s*(\d+)(?:,\s*[\d.]+)?\)$/i);
  if (rgb)
    return (
      "#" +
      rgb
        .slice(1)
        .map((s) => Math.min(255, +s).toString(16).padStart(2, "0"))
        .join("")
    );
  return "#182338";
}

export function TextColor({
  color,
  t,
  change,
}: {
  color: string | null;
  t: (key: string) => string;
  change: (color: string) => void;
}) {
  const mixed = color === null;
  return (
    <input
      type="color"
      aria-label={t("color")}
      aria-description={mixed ? t("mixed") : undefined}
      title={mixed ? t("color") + " · " + t("mixed") : t("color")}
      className={mixed ? "mixed-color" : undefined}
      value={colorHex(color)}
      onChange={(e) => change(e.target.value)}
    />
  );
}
