//go:build e2e

package main

import (
	"context"
	"log"
	"os"
	"slices"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/mcp"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Preview a different slide while real, uncommitted text and a nonempty
// selection belong to the editor. A document revision check alone would
// miss a lost caret, a stale focus target or a replaced editing surface.
func smokePreviewDuringInput(h *host, wait, eval func(string)) {
	eval(`document.querySelector(".paper [data-id=title]").dispatchEvent(new MouseEvent("dblclick",{bubbles:true}))`)
	wait(`!!document.querySelector(".ProseMirror[contenteditable=true]")`)
	eval(`(()=>{
    const field=document.querySelector(".ProseMirror");
    field.focus();
    const selection=window.getSelection();
    selection.selectAllChildren(field);
    document.execCommand("insertText",false,"输入尚未提交 Draft 17");
  })()`)
	wait(`document.activeElement?.matches(".ProseMirror") && document.activeElement.textContent==="输入尚未提交 Draft 17"`)
	eval(`(()=>{
    const field=document.activeElement;
    const node=document.createTreeWalker(field,NodeFilter.SHOW_TEXT).nextNode();
    const selection=window.getSelection();
    selection.setBaseAndExtent(node,2,node,6);
    const text=selection.toString(), dom=field.innerHTML;
    let lostFocus=false;
    field.addEventListener("blur",()=>{lostFocus=true},{once:true});
    window.checkDraftSelection=()=>document.activeElement===field&&!lostFocus&&field.isConnected&&field.innerHTML===dom&&
      text==="尚未提交"&&selection.toString()===text&&selection.anchorNode===node&&selection.focusNode===node&&
      selection.anchorOffset===2&&selection.focusOffset===6
  })()`)
	wait(`window.checkDraftSelection()`)
	before := h.doc.Read()
	verify := func() {
		wait(`window.checkDraftSelection()`)
		mygo.RunOnMain(func() {
			if h.doc.Read() != before || h.slideID != "threshold" || h.index != 0 || !slices.Equal(h.selection, []string{"title"}) {
				log.Fatal("preview changed editor state")
			}
			for _, p := range h.previews {
				if p.window != nil && p.window.IsFocused() {
					log.Fatal("preview grabbed keyboard focus")
				}
			}
		})
	}
	verify()
	svc := mcp.Service{Store: h.doc, Preview: h.preview, Release: h.release}
	ctx := context.Background()
	p, err := svc.Call(ctx, "wait_for_render_settle", O{"expected_revision": float64(before.Revision), "slide_id": "density", "step_index": 0.0, "timeout_ms": 20000.0})
	if err != nil || p["ready"] != true || p["slide_id"] != "density" {
		log.Fatal("independent preview failed: ", err)
	}
	file := store.Str(p["capture_target"])
	if f, e := os.Stat(file); e != nil || f.Size() < 8000 {
		log.Fatal("preview did not produce a complete frame")
	}
	verify()
	if _, err = svc.Call(ctx, "release_preview", O{"preview_id": p["preview_id"]}); err != nil {
		log.Fatal(err)
	}
	if _, e := os.Stat(file); !os.IsNotExist(e) {
		log.Fatal("capture not released")
	}
	verify()
	eval(`document.activeElement.dispatchEvent(new KeyboardEvent("keydown",{key:"Escape",bubbles:true,cancelable:true}));delete window.checkDraftSelection`)
	wait(`!document.querySelector(".ProseMirror") && document.querySelector(".paper [data-id=title]")?.textContent.includes("15")`)
	if h.doc.Read() != before {
		log.Fatal("cancel after preview wrote a pending edit")
	}
	log.Print("Native MCP preview kept in-progress text, focus, selection, slide and revision intact")
}
