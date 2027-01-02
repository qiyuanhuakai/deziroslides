package store

import (
	"strings"
	"testing"
)

func TestInlineFamilyAllowList(t *testing.T) {
	for _, name := range []string{"Maple Mono NF CN", "A ._+-49", "  藏文ཀ༠ ", "e\u0301", "Ⅲ", strings.Repeat("中", 128)} {
		if !safeFamily(name) {
			t.Errorf("rejected %q", name)
		}
	}
	for _, name := range []string{"", "  ", "a\tb", "A\u200b", "\x00", "<x>", "x;color:red", "X'", "A,B", "🔥", "a\xff", "Foo\n", strings.Repeat("中", 129)} {
		if safeFamily(name) {
			t.Errorf("accepted %q", name)
		}
		if _, ok := inlineFormat(O{"fontFamily": name}); ok {
			t.Errorf("generated css for %q", name)
		}
	}
}
