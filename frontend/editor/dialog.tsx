import { useLayoutEffect, useRef, type ReactNode } from "react";
import { X } from "lucide-react";
import { IconButton } from "./toolbar";
import { translate } from "../i18n";
import type { View } from "../bridge";
import "./dialog.css";
export function Dialog({
  title,
  view,
  children,
  footer,
  close,
  wide = false,
}: {
  title: string;
  view: View;
  children: ReactNode;
  footer?: ReactNode;
  close: () => void;
  wide?: boolean;
}) {
  const root = useRef<HTMLDialogElement>(null),
    t = translate(view.prefs.language);
  useLayoutEffect(() => {
    const el = root.current!;
    el.showModal();
    return () => el.close();
  }, []);
  return (
    <dialog
      className={"editor-dialog" + (wide ? " wide" : "")}
      ref={root}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault();
        close();
      }}
    >
      <header>
        <strong>{title}</strong>
        <span className="float">
          <IconButton label={t("close")} onClick={close}>
            <X />
          </IconButton>
        </span>
      </header>
      <section className="dialog-body">{children}</section>
      {footer && <footer className="float">{footer}</footer>}
    </dialog>
  );
}
