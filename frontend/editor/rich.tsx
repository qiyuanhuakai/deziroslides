import { useEditor, EditorContent } from "@tiptap/react";
import StarterKit from "@tiptap/starter-kit";
import { TextStyleKit } from "@tiptap/extension-text-style";
import { Bold, Italic, Check } from "lucide-react";
import { sanitize } from "../engine/content";
import { Obj } from "../engine/plan";
import { useEffect, useRef } from "react";
export function Inline({
  obj,
  box,
  finish,
  t,
}: {
  obj: Obj;
  box: number[];
  finish: (html?: string) => void;
  t: (k: string) => string;
}) {
  const [x, y, w, h] = box,
    ref = useRef<HTMLDivElement>(null),
    done = useRef(false);
  const editor = useEditor({
    extensions: [StarterKit.configure({ link: false }), TextStyleKit],
    content: sanitize(obj.content ?? obj.text ?? ""),
    autofocus: "all",
  });
  function commit(cancel = false) {
    if (done.current) return;
    done.current = true;
    finish(!cancel && editor?.can().undo() ? editor?.getHTML() : undefined);
  }
  useEffect(() => {
    if (!editor) return;
    const outside = (e: PointerEvent) => {
      if (!ref.current?.contains(e.target as Node)) commit();
    };
    document.addEventListener("pointerdown", outside, true);
    const blur = () => commit();
    window.addEventListener("blur", blur);
    return () => {
      document.removeEventListener("pointerdown", outside, true);
      window.removeEventListener("blur", blur);
    };
  }, [editor]);
  return (
    <div
      ref={ref}
      className="inline"
      style={{
        left: x,
        top: y,
        width: Math.max(w, 90),
        minHeight: h,
        fontSize: Math.max(12, ((obj.style?.fontSize ?? 26) * w) / obj.w),
        textAlign:
          obj.style?.textAlign ?? (obj.type === "shape" ? "center" : "left"),
        fontFamily: obj.style?.fontFamily,
      }}
      onKeyDown={(e) => {
        if (e.key === "Escape" || (e.ctrlKey && e.key === "Enter"))
          commit(e.key === "Escape");
        e.stopPropagation();
      }}
    >
      <div
        className="float format"
        style={{
          top: y > 52 ? -47 : h + 6,
          left: Math.max(-x + 6, Math.min(0, innerWidth - x - 225)),
        }}
        onMouseDown={(e) => {
          if (
            e.target instanceof HTMLButtonElement ||
            e.target instanceof SVGElement
          )
            e.preventDefault();
        }}
      >
        <button
          title={t("bold")}
          onClick={() => editor?.chain().focus().toggleBold().run()}
        >
          <Bold />
        </button>
        <button
          title={t("italic")}
          onClick={() => editor?.chain().focus().toggleItalic().run()}
        >
          <Italic />
        </button>
        <input
          type="color"
          title={t("color")}
          onChange={(e) =>
            editor?.chain().focus().setColor(e.target.value).run()
          }
        />
        <input
          type="number"
          min={5}
          max={512}
          defaultValue={obj.style?.fontSize ?? 26}
          title={t("fontSize")}
          onChange={(e) => {
            if (+e.target.value > 0)
              editor
                ?.chain()
                .setFontSize(e.target.value + "px")
                .run();
          }}
        />
        <button title={t("yes")} onClick={() => commit()}>
          <Check />
        </button>
      </div>
      <EditorContent editor={editor} />
    </div>
  );
}
