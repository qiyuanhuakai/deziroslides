import { useEditor, useEditorState, EditorContent } from "@tiptap/react";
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
} from "lucide-react";
import { sanitize, fromMarkdown } from "../engine/content";
import { fontStack } from "../engine/scene";
import { Obj } from "../engine/plan";
import { useEffect, useRef, useState } from "react";
import { send } from "../bridge";
import { IconButton, colorHex } from "./toolbar";

export function Inline({
  obj,
  box,
  finish,
  t,
}: {
  obj: Obj;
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
      Subscript,
      Superscript,
    ],
    content: sanitize(obj.content ?? obj.text ?? ""),
    autofocus: "all",
    editorProps: {
      transformPastedHTML: (html) => sanitize(html),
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
      size: editor?.getAttributes("textStyle").fontSize,
      color: editor?.getAttributes("textStyle").color,
      sup: editor?.isActive("superscript"),
      sub: editor?.isActive("subscript"),
      bullets: editor?.isActive("bulletList"),
      numbers: editor?.isActive("orderedList"),
      link: editor?.getAttributes("link").href,
      spacing: editor?.getAttributes("textStyle").lineHeight,
    }),
  });
  async function commit(cancel = false, after?: string) {
    if (done.current) return;
    done.current = true;
    await finish(
      !cancel && editor?.can().undo() ? sanitize(editor.getHTML()) : undefined,
    );
    if (after) await send(after);
  }
  useEffect(() => {
    if (!editor) return;
    const outside = (e: PointerEvent) => {
      if (!ref.current?.contains(e.target as Node)) commit();
    };
    // A system color dialog temporarily deactivates the WebView.
    const blur = () => {
      if (!document.activeElement?.matches(".format input[type=color]"))
        commit();
    };
    document.addEventListener("pointerdown", outside, true);
    window.addEventListener("blur", blur);
    return () => {
      document.removeEventListener("pointerdown", outside, true);
      window.removeEventListener("blur", blur);
    };
  }, [editor]);
  const baseSize = obj.style?.fontSize ?? 26;
  const size = parseFloat(marks?.size) || baseSize;
  const sizeInput = useRef<HTMLInputElement>(null);
  useEffect(() => {
    const input = sizeInput.current;
    if (input && input !== document.activeElement) input.value = String(size);
  }, [size]);
  const scale = Math.max(w / obj.w, 12 / baseSize);
  return (
    <div
      ref={ref}
      className="inline"
      style={{
        left: x,
        top: y,
        width: Math.max(w, 90),
        minHeight: h,
        textAlign:
          obj.style?.textAlign ?? (obj.type === "shape" ? "center" : "left"),
        fontFamily: fontStack(obj.style?.fontFamily),
        fontWeight: obj.style?.fontWeight,
        fontSize: baseSize,
        color: obj.style?.color,
        backgroundColor:
          obj.style?.bg || (obj.type === "shape" ? "#e6edff" : "white"),
      }}
      onKeyDownCapture={(e) => {
        if (e.nativeEvent.isComposing || e.keyCode === 229) return;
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
              (ref.current?.parentElement?.clientWidth ?? innerWidth) - x - 330,
            ),
          ),
        }}
        onMouseDown={(e) => {
          if ((e.target as Element).closest("button")) e.preventDefault();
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
        <input
          type="color"
          aria-label={t("color")}
          title={t("color")}
          value={colorHex(marks?.color ?? obj.style?.color)}
          onChange={(e) =>
            editor?.chain().focus().setColor(e.target.value).run()
          }
        />
        <input
          type="number"
          ref={sizeInput}
          min={5}
          max={512}
          defaultValue={size}
          title={t("fontSize")}
          aria-label={t("fontSize")}
          onFocus={(e) => e.currentTarget.select()}
          onBlur={(e) => {
            e.currentTarget.value = String(size);
          }}
          onKeyDown={(e) => {
            if (e.key === "Enter" && !e.nativeEvent.isComposing) {
              e.preventDefault();
              editor?.commands.focus();
            }
          }}
          onChange={(e) => {
            if (e.target.value && e.target.validity.valid)
              editor
                ?.chain()
                .setFontSize(e.target.value + "px")
                .run();
          }}
        />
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
                  editor?.chain().setLineHeight(e.target.value).run();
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
      <EditorContent editor={editor} style={{ zoom: scale, lineHeight: 1.2 }} />
    </div>
  );
}
