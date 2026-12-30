package formula

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Keep the editor's optional dollar delimiters, nesting/attachment limits
// and diagnostics, including inside formulas containing quoted Unicode.
func typstSource(raw string) (string, int, error) {
	if utf8.RuneCountInString(raw) > 8192 {
		return "", 0, &Error{"Typst", 8192, "", "Typst math is limited to 8192 characters"}
	}
	src := strings.TrimLeftFunc(raw, unicode.IsSpace)
	offset := utf8.RuneCountInString(raw[:len(raw)-len(src)])
	src = strings.TrimRightFunc(src, unicode.IsSpace)
	if len(src) >= 2 && src[0] == '$' && src[len(src)-1] == '$' {
		src = src[1 : len(src)-1]
		offset++
	}
	s := []rune(src)
	fail := func(i int, why string) (string, int, error) {
		var token string
		if i < len(s) {
			token = string(s[i])
		}
		return "", 0, &Error{"Typst", offset + i, token, why}
	}
	var stack []int
	quoted, last, scripts := -1, -1, 0
	const open, close, ops = "([{", ")]}", "/^_"
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quoted >= 0 {
			if c == '\\' {
				i++
			} else if c == '"' {
				quoted = -1
				last = i
			}
			continue
		}
		if unicode.IsSpace(c) {
			continue
		}
		switch c {
		case '"':
			quoted = i
			continue
		case '#':
			return fail(i, "Typst code is not supported in math")
		case '$':
			return fail(i, "Unexpected math delimiter")
		case '/':
			if i+1 < len(s) && strings.ContainsRune("/*", s[i+1]) {
				return fail(i, "Comments are not supported in math")
			}
		case '\\':
			if i+1 < len(s) && strings.ContainsRune("[]{}()$#\"/\\", s[i+1]) {
				i++
			}
			last = i
			continue
		}
		if strings.ContainsRune(open, c) {
			if len(stack) >= 48 {
				return fail(i, "Formula nesting limit")
			}
			stack = append(stack, i)
		} else if j := strings.IndexRune(close, c); j >= 0 {
			if len(stack) == 0 || s[stack[len(stack)-1]] != rune(open[j]) {
				return fail(i, "Unmatched delimiter")
			}
			stack = stack[:len(stack)-1]
		}
		if strings.ContainsRune(close+",;/", c) && last >= 0 && strings.ContainsRune(ops, s[last]) {
			return fail(last, "Missing operand")
		}
		if strings.ContainsRune(ops, c) {
			if c == '/' && (last < 0 || strings.ContainsRune(open+",;", s[last])) {
				return fail(i, "Missing numerator")
			}
			scripts++
			if scripts > 400 {
				return fail(i, "Too many attachments or fractions")
			}
		}
		last = i
	}
	if quoted >= 0 {
		return fail(quoted, "Unclosed string")
	}
	if len(stack) > 0 {
		return fail(stack[len(stack)-1], "Unclosed delimiter")
	}
	if last < 0 {
		return fail(0, "Empty Typst formula")
	}
	if strings.ContainsRune(ops, s[last]) {
		return fail(last, "Missing operand")
	}
	return src, offset, nil
}
