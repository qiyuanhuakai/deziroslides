package store

// No flattened glyphs or screenshots. Each term stays an equation so the
// author can edit its source and layout independently of the derivation.
func (l *lesson) rearrange() error {
	t := l.tx
	l.head(t("代数    /    方程变形", "ALGEBRA    /    REARRANGING AN EQUATION"), t("两边同减常数，再除以系数", "Subtract 3 on both sides, then divide by 2"))
	const teal, amber, ink, blue = "#64E1C8", "#FFBB70", "#E9F3FF", "#91B7FE"
	l.member(l.text("given", t("原式", "Given"), 76, 245, 200, 53, 25, "#A7C4DF", 540))
	l.shape("divider", "rect", 74, 352, 1130, 2, "#28425D")
	l.member(l.text("result", t("变形", "Result"), 76, 430, 200, 53, 25, "#A7C4DF", 540))
	l.member(l.text("reason", t("两个 x 分别标记，便于追踪每一项。", "The two occurrences of x have distinct identities."), 76, 558, 1120, 84, 29, "#E0EAF9", 530))
	term := func(id, key, src, col string, x, y, w float64) any {
		l.add(O{"id": id, "name": id + "  ·  " + src, "type": "equation", "source": src, "x": x, "y": y, "w": w, "h": 97.,
			"data":  O{"syntax": "latex", "display": true, "termKey": key},
			"style": O{"color": col, "fontSize": 55., "textAlign": "center", "verticalAlign": "middle"}})
		return id
	}
	start := []any{
		term("xFirst", "left-x", "x", teal, 305, 220, 88), term("addThree", "constant", "+3", amber, 407, 220, 140),
		term("plus", "plus", "+", ink, 561, 220, 84), term("xSecond", "right-x", "x", blue, 661, 220, 88),
		term("equals", "equals", "=", ink, 765, 220, 90), term("nine", "nine", "9", ink, 874, 220, 80),
	}
	next := []any{
		term("first", "left-x", "x", teal, 305, 406, 88), term("combine", "plus", "+", ink, 411, 406, 84),
		term("second", "right-x", "x", blue, 517, 406, 88), term("eqNext", "equals", "=", ink, 626, 406, 90),
		term("total", "nine", "9", ink, 740, 406, 80), term("minusThree", "constant", "-3", amber, 845, 406, 140),
	}
	merged := []any{term("twice", "twice", "2x", teal, 445, 406, 150), term("eqMerged", "equals", "=", ink, 626, 406, 90), term("six", "six", "6", ink, 740, 406, 80)}
	finish := []any{term("solution", "twice", "x", teal, 508, 406, 88), term("eqFinal", "equals", "=", ink, 626, 406, 90), term("answer", "six", "3", amber, 740, 406, 80)}
	for i, caption := range []string{
		t("两边同时减去 3，左边的常数项抵消。", "Subtract 3 from both sides to cancel the constant on the left."),
		t("左边合并同类项，右边计算 9 − 3。", "Combine like terms on the left. Evaluate 9 − 3 on the right."),
		t("两边同时除以 2，得到 x = 3。", "Divide both sides by 2 to obtain x = 3."),
	} {
		sid := []string{"subtract", "simplify", "divide"}[i]
		op := O{"op_id": sid + "_caption", "targetId": "reason", "action": "update", "at": 0., "set": O{"content": caption}, "anim": O{"type": "morph", "duration": 0.}}
		l.steps = append(l.steps, O{"id": sid, "title": caption, "ops": []any{op}})
	}
	l.params = append(l.params, O{"id": "reasonInk", "type": "color", "label": t("讲解文字", "Explanation color"), "default": "#E0EAF9", "bindings": []any{O{"slot": "reason", "property": "style.color"}}})
	l.finish(t("方程推导", "Equation steps"))
	Obj(List(l.doc["components"])[0])["atomic"] = false
	for _, cmd := range []O{
		{"step_id": "subtract", "from": start, "to": next, "copy": true, "duration_ms": 950., "emphasis": []any{"minusThree"}},
		{"step_id": "simplify", "from": next, "to": merged, "pairs": []any{
			O{"kind": "merge", "from": []any{"first", "combine", "second"}, "to": []any{"twice"}},
			O{"kind": "merge", "from": []any{"total", "minusThree"}, "to": []any{"six"}},
		}},
		{"step_id": "divide", "from": merged, "to": finish, "emphasis": []any{"answer"}},
	} {
		if err := pairTerms(l.scene, cmd); err != nil {
			return err
		}
	}
	first := Obj(l.steps[0])
	first["motion"] = append(List(first["motion"]), lessonAction("showResult", "fade", "result", 350))
	return nil
}
