import { useEditor, useEditorState, EditorContent } from "@tiptap/react";
import { Extension } from "@tiptap/core";
import { Selection, TextSelection } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import StarterKit from "@tiptap/starter-kit";
import { TextStyleKit } from "@tiptap/extension-text-style";
import Subscript from "@tiptap/extension-subscript";
import Superscript from "@tiptap/extension-superscript";
import {
  Bold,
  Italic,
  Check,
  X,
  Ellipsis,
  Superscript as Sup,
  Subscript as Sub,
  List,
  ListOrdered,
  Link2,
  AlignCenter,
} from "lucide-react";
import { sanitize, fromMarkdown } from "../engine/content";
import { fontStack } from "../engine/scene";
import { Obj } from "../engine/plan";
import { useEffect, useRef, useState } from "react";
import { send } from "../bridge";
import { IconButton, TextColor } from "./toolbar";
import { openMenu } from "../overlay/menu";
import { fontUnits } from "./fontUnits";
import { selectionFormat } from "./textFormat";

// Block formatting stays with the paragraph when authors edit spans or
// paste new text. Limit the attributes to the same properties as rich().
const ParagraphFormat = Extension.create({
  name: "paragraphFormat",
  addGlobalAttributes() {
    const attributes = Object.fromEntries(
      [
        "margin-bottom",
        "text-align",
        "text-wrap",
        "line-height",
        "font-size",
        "font-family",
        "font-weight",
        "font-style",
        "color",
      ].map((property) => {
        const id = "block-" + property;
        return [
          id,
          {
            default: null,
            parseHTML: (el: HTMLElement) =>
              el.style.getPropertyValue(property) || null,
            renderHTML: (a: Obj) =>
              a[id] ? { style: property + ":" + a[id] } : {},
          },
        ];
      }),
    );
    return [{ types: ["paragraph"], attributes }];
  },
});

// Browser selectionchange is asynchronous. A fast Shift+Arrow followed by
// a toolbar click can otherwise format the previous range. Read both ends
// before focus leaves the document, including a backward selection.
function syncRange(view: EditorView) {
  if (view.composing || view.isDestroyed) return;
  const sel = view.dom.ownerDocument.getSelection();
  if (
    !sel?.anchorNode ||
    !sel.focusNode ||
    !view.dom.contains(sel.anchorNode) ||
    !view.dom.contains(sel.focusNode)
  )
    return;
  const a = view.posAtDOM(sel.anchorNode, sel.anchorOffset);
  const b = view.posAtDOM(sel.focusNode, sel.focusOffset);
  const { selection, doc, tr } = view.state;
  if (a < 0 || b < 0 || (a === selection.anchor && b === selection.head))
    return;
  const next = TextSelection.between(doc.resolve(a), doc.resolve(b));
  if (!selection.eq(next)) view.dispatch(tr.setSelection(next));
}

let activeCommit: (() => Promise<void>) | undefined;
let writing: Promise<void> | undefined;
export async function finishInline() {
  await activeCommit?.();
  await writing;
}

export function Inline({
  obj,
  preference,
  box,
  finish,
  t,
}: {
  obj: Obj;
  preference?: string;
  box: number[];
  finish: (html?: string) => Promise<void>;
  t: (k: string) => string;
}) {
  const [x, y, w, h] = box,
    ref = useRef<HTMLDivElement>(null),
    done = useRef(false);
  const [extended, expand] = useState(false),
    [url, link] = useState<string>();
  const editor = useEditor({
    extensions: [
      StarterKit.configure({
        link: {
          openOnClick: false,
          autolink: false,
          linkOnPaste: false,
          protocols: ["https"],
          isAllowedUri: (v) => /^https:\/\/[^\s\\]+$/i.test(v),
        },
      }),
      TextStyleKit,
      ParagraphFormat,
      Subscript,
      Superscript,
    ],
    content: sanitize(obj.content ?? obj.text ?? ""),
    autofocus: "all",
    editorProps: {
      transformPastedHTML: (html) => sanitize(html),
      handleDOMEvents: {
        keyup(view, event) {
          if (!event.isComposing && /^(Arrow|Home|End)/.test(event.key))
            syncRange(view);
          return false;
        },
        blur(view, event) {
          if (
            event.relatedTarget instanceof Element &&
            event.relatedTarget.closest(".format")
          )
            syncRange(view);
          return false;
        },
      },
      handleKeyDown(view, event) {
        // Immediately after focus ProseMirror treats a collapsed DOM range at
        // the start as a browser reset. Honor explicit keyboard navigation.
        if (event.isComposing || event.shiftKey || event.altKey) return false;
        const { selection, doc, tr } = view.state;
        const mod = event.ctrlKey || event.metaKey;
        const all = selection.from === 0 && selection.to === doc.content.size;
        const start = mod
          ? event.key === "Home"
          : all && event.key === "ArrowLeft";
        const end = mod
          ? event.key === "End"
          : all && event.key === "ArrowRight";
        if (!start && !end) return false;
        view.dispatch(
          tr
            .setSelection(start ? Selection.atStart(doc) : Selection.atEnd(doc))
            .scrollIntoView(),
        );
        return true;
      },
      handlePaste: (_view, event): boolean => {
        const raw = event.clipboardData?.getData("text/plain");
        if (
          !raw ||
          !/(^|\n)(#{1,5}\s|[-*+]\s|\d+\.\s)|\*\*[^\n]+\*\*|\[[^\]]+\]\(https:\/\//.test(
            raw,
          )
        )
          return false;
        event.preventDefault();
        return editor?.commands.insertContent(fromMarkdown(raw)) ?? false;
      },
      attributes: {
        role: "textbox",
        "aria-label": t("editInline"),
        "aria-multiline": "true",
      },
    },
  });
  const marks = useEditorState({
    editor,
    selector: ({ editor }) => ({
      bold: editor?.isActive("bold"),
      italic: editor?.isActive("italic"),
      ...selectionFormat(editor, obj.style),
      sup: editor?.isActive("superscript"),
      sub: editor?.isActive("subscript"),
      bullets: editor?.isActive("bulletList"),
      numbers: editor?.isActive("orderedList"),
      balanced:
        editor?.getAttributes("paragraph")["block-text-wrap"] === "balance",
      link: editor?.getAttributes("link").href,
      spacing:
        editor?.getAttributes("paragraph")["block-line-height"] ??
        editor?.getAttributes("textStyle").lineHeight,
      gap:
        parseFloat(
          editor?.getAttributes("paragraph")["block-margin-bottom"] ?? "0",
        ) || 0,
    }),
  });
  const baseSize = obj.style?.fontSize ?? 26;
  const { unit, fromPx, toPx } = fontUnits(preference);
  const size =
    marks?.size === null ? "" : String(fromPx(marks?.size ?? baseSize));
  const sizeInput = useRef<HTMLInputElement>(null);
  const sizeDirty = useRef(false);
  useEffect(() => {
    if (sizeInput.current && !sizeDirty.current) sizeInput.current.value = size;
  }, [size]);
  // Enter, blur, toolbar buttons and native save all flush the same draft.
  // Typing a multi-digit value should create just one formatting change.
  function applySize(cancel = false) {
    const input = sizeInput.current;
    if (!input || !sizeDirty.current || !editor || editor.isDestroyed) return;
    sizeDirty.current = false;
    if (!cancel && input.value && input.validity.valid) {
      const value = input.valueAsNumber;
      editor.commands.setFontSize(toPx(value) + "px");
      input.value = String(value);
    } else {
      const current = selectionFormat(editor, obj.style).size;
      input.value = current === null ? "" : String(fromPx(current));
    }
  }
  async function commit(cancel = false, after?: string) {
    if (done.current) return;
    applySize(cancel);
    done.current = true;
    const current = finish(
      !cancel && editor?.can().undo() ? sanitize(editor.getHTML()) : undefined,
    );
    writing = current;
    try {
      await current;
    } finally {
      if (writing === current) writing = undefined;
    }
    if (after) await send(after);
  }
  useEffect(() => {
    if (!editor) return;
    const flush = async () => {
      if (editor.view.composing) {
        (editor.view.dom as HTMLElement).blur();
        await new Promise<void>((resolve) =>
          requestAnimationFrame(() => resolve()),
        );
        if (!editor.isDestroyed && editor.view.composing)
          throw new Error("COMPOSITION_PENDING");
      }
      await commit();
    };
    activeCommit = flush;
    const outside = (e: PointerEvent) => {
      if (
        !(e.target as Element).closest(".dz-menu") &&
        !ref.current?.contains(e.target as Node)
      )
        commit();
    };
    // A system color dialog temporarily deactivates the WebView.
    const blur = () => {
      if (!document.activeElement?.matches(".format input[type=color]"))
        commit();
    };
    document.addEventListener("pointerdown", outside, true);
    window.addEventListener("blur", blur);
    return () => {
      if (activeCommit === flush) activeCommit = undefined;
      document.removeEventListener("pointerdown", outside, true);
      window.removeEventListener("blur", blur);
    };
  }, [editor, unit]);
  const scale = Math.max(w / obj.w, 0.12);
  return (
    <div
      ref={ref}
      className="inline"
      onContextMenu={(e) => {
        if (!editor || (e.target as Element).closest("input,textarea")) return;
        e.preventDefault();
        e.stopPropagation();
        syncRange(editor.view);
        const selected = !editor.state.selection.empty;
        const clipboard = (id: string, hint: string) => ({
          id,
          label: t(id),
          hint,
          disabled: !selected,
          run: () => {
            editor.commands.focus();
            document.execCommand(id);
          },
        });
        openMenu(
          e.nativeEvent,
          [
            clipboard("cut", "Ctrl+X"),
            clipboard("copy", "Ctrl+C"),
            {
              id: "paste",
              label: t("paste"),
              hint: "Ctrl+V",
              run: async () => {
                editor.commands.focus();
                if (!document.execCommand("paste")) {
                  try {
                    const text = await navigator.clipboard.readText();
                    if (!editor.isDestroyed) editor.view.pasteText(text);
                  } catch {
                    editor.commands.focus();
                  }
                }
              },
            },
            {
              id: "selectAll",
              label: t("selectAll"),
              hint: "Ctrl+A",
              run: () => editor.chain().focus().selectAll().run(),
            },
            {
              id: "bold",
              label: t("bold"),
              group: true,
              checked: editor.isActive("bold"),
              run: () => editor.chain().focus().toggleBold().run(),
            },
            {
              id: "italic",
              label: t("italic"),
              checked: editor.isActive("italic"),
              run: () => editor.chain().focus().toggleItalic().run(),
            },
          ],
          t("canvasMenu"),
          e.currentTarget.closest<HTMLElement>(".editor")!,
        );
      }}
      style={{
        left: x,
        top: y,
        width: Math.max(w, 1),
        minHeight: h,
        textAlign:
          obj.style?.textAlign ?? (obj.type === "shape" ? "center" : "left"),
        fontFamily: fontStack(obj.style?.fontFamily),
        fontWeight: obj.style?.fontWeight,
        fontSize: baseSize,
        color: obj.style?.color ?? "#17223b",
        backgroundColor: "transparent",
        alignItems:
          obj.style?.verticalAlign === "top"
            ? "flex-start"
            : obj.style?.verticalAlign === "bottom"
              ? "flex-end"
              : "center",
        letterSpacing: (obj.style?.letterSpacing ?? 0) * scale,
        fontStyle: obj.style?.italic ? "italic" : "normal",
        textDecoration: obj.style?.underline ? "underline" : "none",
        boxSizing: "border-box",
        padding: ["Top", "Right", "Bottom", "Left"]
          .map(
            (side) =>
              (obj.style?.["padding" + side] ?? obj.style?.padding ?? 0) *
                scale +
              "px",
          )
          .join(" "),
      }}
      onKeyDownCapture={(e) => {
        if (e.nativeEvent.isComposing || e.keyCode === 229) return;
        if (e.key === "Escape" && e.target === sizeInput.current) {
          e.preventDefault();
          e.stopPropagation();
          applySize(true);
          editor?.commands.focus();
          return;
        }
        const ctrl = e.ctrlKey || e.metaKey;
        const save = ctrl && e.key.toLowerCase() === "s";
        if (e.key === "Escape" || (ctrl && e.key === "Enter") || save) {
          e.preventDefault();
          e.stopPropagation();
          commit(
            e.key === "Escape",
            save ? (e.shiftKey ? "saveAs" : "save") : undefined,
          );
        }
      }}
      onKeyDown={(e) => e.stopPropagation()}
    >
      <div
        className="float format"
        role="group"
        aria-label={t("textStyle")}
        style={{
          top: y > 54 ? -49 : h + 6,
          left: Math.max(
            -x + 6,
            Math.min(
              0,
              (ref.current?.parentElement?.clientWidth ?? innerWidth) - x - 370,
            ),
          ),
        }}
        onMouseDown={(e) => {
          if (editor?.isFocused) syncRange(editor.view);
          if ((e.target as Element).closest("button")) {
            e.preventDefault();
            applySize();
          }
        }}
      >
        <IconButton
          label={t("bold")}
          shortcut="Ctrl+B"
          active={marks?.bold}
          onClick={() => editor?.chain().focus().toggleBold().run()}
        >
          <Bold />
        </IconButton>
        <IconButton
          label={t("italic")}
          shortcut="Ctrl+I"
          active={marks?.italic}
          onClick={() => editor?.chain().focus().toggleItalic().run()}
        >
          <Italic />
        </IconButton>
        <TextColor
          color={marks ? marks.color : (obj.style?.color ?? "#17223b")}
          t={t}
          change={(color) => editor?.chain().focus().setColor(color).run()}
        />
        <input
          type="number"
          ref={sizeInput}
          className="font-size"
          placeholder={size === "" ? t("mixed") : undefined}
          aria-description={size === "" ? t("mixed") : undefined}
          step="any"
          min={fromPx(5)}
          max={fromPx(512)}
          defaultValue={size}
          title={t("fontSize")}
          aria-label={t("fontSize")}
          onFocus={(e) => e.currentTarget.select()}
          onBlur={() => applySize()}
          onKeyDown={(e) => {
            if (e.key === "Enter" && !e.nativeEvent.isComposing) {
              e.preventDefault();
              applySize();
              editor?.commands.focus();
            }
          }}
          onChange={() => {
            sizeDirty.current = true;
          }}
        />
        <button
          type="button"
          className="font-unit"
          title={t("fontUnit")}
          aria-label={t("fontUnit") + " · " + unit}
          onClick={() => {
            applySize();
            void send("fontUnit", unit === "px" ? "pt" : "px");
            editor?.commands.focus();
          }}
        >
          {unit}
        </button>
        <span className="divider" />
        <IconButton
          label={t("moreFormat")}
          active={extended}
          onClick={() => expand(!extended)}
        >
          <Ellipsis />
        </IconButton>
        {extended && (
          <div
            className="float advanced-format"
            style={
              y > 115
                ? { bottom: "calc(100% + 6px)" }
                : { top: "calc(100% + 6px)" }
            }
          >
            <IconButton
              label={t("superscript")}
              active={marks?.sup}
              onClick={() =>
                editor
                  ?.chain()
                  .focus()
                  .unsetSubscript()
                  .toggleSuperscript()
                  .run()
              }
            >
              <Sup />
            </IconButton>
            <IconButton
              label={t("subscript")}
              active={marks?.sub}
              onClick={() =>
                editor
                  ?.chain()
                  .focus()
                  .unsetSuperscript()
                  .toggleSubscript()
                  .run()
              }
            >
              <Sub />
            </IconButton>
            <IconButton
              label={t("listBullets")}
              active={marks?.bullets}
              onClick={() => editor?.chain().focus().toggleBulletList().run()}
            >
              <List />
            </IconButton>
            <IconButton
              label={t("listNumbers")}
              active={marks?.numbers}
              onClick={() => editor?.chain().focus().toggleOrderedList().run()}
            >
              <ListOrdered />
            </IconButton>
            <IconButton
              label={t("balanceLines")}
              active={marks?.balanced}
              onClick={() =>
                editor
                  ?.chain()
                  .focus()
                  .updateAttributes("paragraph", {
                    "block-text-wrap": marks?.balanced ? null : "balance",
                  })
                  .run()
              }
            >
              <AlignCenter />
            </IconButton>
            <IconButton
              label={t("link")}
              active={!!marks?.link}
              onClick={() =>
                link(url === undefined ? (marks?.link ?? "") : undefined)
              }
            >
              <Link2 />
            </IconButton>
            <input
              type="number"
              title={t("lineHeight")}
              aria-label={t("lineHeight")}
              min=".5"
              max="5"
              step=".1"
              value={marks?.spacing ?? obj.style?.lineHeight ?? 1.2}
              onChange={(e) => {
                if (e.target.value && e.target.validity.valid)
                  editor
                    ?.chain()
                    .updateAttributes("paragraph", {
                      "block-line-height": e.target.value,
                    })
                    .run();
              }}
            />
            <input
              type="number"
              min={0}
              max={320}
              step="any"
              title={t("spaceAfter")}
              aria-label={t("spaceAfter")}
              value={marks?.gap ?? 0}
              onChange={(e) => {
                if (e.target.value && e.target.validity.valid)
                  editor
                    ?.chain()
                    .updateAttributes("paragraph", {
                      "block-margin-bottom": Number(e.target.value) + "px",
                    })
                    .run();
              }}
            />
            {url !== undefined && (
              <div className="format-url">
                <input
                  autoFocus
                  aria-label={t("link")}
                  type="url"
                  placeholder={t("linkHint")}
                  value={url}
                  onChange={(e) => link(e.target.value)}
                />
                <IconButton
                  label={t("apply")}
                  disabled={!!url && !/^https:\/\/[^\s\\]+$/i.test(url)}
                  onClick={() => {
                    const c = editor?.chain().focus().extendMarkRange("link");
                    if (url) c?.setLink({ href: url }).run();
                    else c?.unsetLink().run();
                    link(undefined);
                  }}
                >
                  <Check />
                </IconButton>
              </div>
            )}
          </div>
        )}
        <IconButton
          label={t("cancelEdit")}
          shortcut="Esc"
          onClick={() => commit(true)}
        >
          <X />
        </IconButton>
        <IconButton
          label={t("finishEdit")}
          shortcut="Ctrl+Enter"
          onClick={() => commit()}
        >
          <Check />
        </IconButton>
      </div>
      <EditorContent
        editor={editor}
        style={{ zoom: scale, lineHeight: obj.style?.lineHeight ?? 1.2 }}
      />
    </div>
  );
}
