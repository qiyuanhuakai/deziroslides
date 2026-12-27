package main

import (
	"strings"
	"unicode/utf8"
)

// Keep a formula editable in the same rich text run. There is no hidden
// image or separate object. One insertion participates in text undo.
func (t *contextTarget) insertInlineEquation(syntax string) {
	if t.blocked || len(t.ids) != 1 || !t.valid() {
		return
	}
	x := t.x
	if x == nil {
		t.editObject(t.id)
		x = t.text
	}
	if x == nil || x.part != nil {
		return
	}
	if x.ime != "" {
		t.notify(t.T("imeFinish"))
		return
	}
	a, b := x.span()
	s := []rune(x.doc.Text().String())
	if a < 0 || b > len(s) {
		return
	}
	raw := string(s[a:b])
	if strings.ContainsAny(raw, "$\n\r") {
		t.notify(t.T("inlineSelection"))
		return
	}
	prefix := "$"
	if syntax == "typst" {
		if t.style["mathSyntax"] != "typst" {
			prefix = "$typst: "
		}
		if strings.TrimSpace(raw) == "" {
			raw = "a / b"
		}
	} else {
		if t.style["mathSyntax"] == "typst" {
			prefix = "$latex: "
		}
		if strings.TrimSpace(raw) == "" {
			raw = `\frac{a}{b}`
		}
	}
	x.InsertText(prefix+raw+"$", false, 0, 0)
	from := a + utf8.RuneCountInString(prefix)
	x.doc.SetSelection(from, from+utf8.RuneCountInString(raw))
	if x.element.Valid() {
		x.element.Focus()
	}
	t.repaint()
}
