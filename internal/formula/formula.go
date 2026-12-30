// Package formula parses math source for native layout and browser display.
// It accepts math expressions only. It has no document evaluator, file loader
// or package resolver. Offsets returned to the editor are Unicode code points.
package formula

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"unicode/utf8"

	"github.com/caelyreth/untie"
	"github.com/caelyreth/untie/mathml"
	"github.com/caelyreth/untie/source"
)

type Error struct {
	Syntax string `json:"-"`
	Offset int    `json:"offset"`
	Token  string `json:"token"`
	Reason string `json:"reason"`
}

func (e *Error) Error() string { return fmt.Sprintf("%s [%d] %s", e.Syntax, e.Offset+1, e.Reason) }

var limits = untie.Limits{
	MaxSourceBytes: 32768, MaxNesting: 96, MaxNodes: 32768, MaxTokens: 32768,
	MaxMacroExpansions: 1000, MaxExpandedTokens: 65536, MaxCallDepth: 64, MaxTableCells: 4096,
}
var muWidth = regexp.MustCompile(` width="([+-]?[0-9]*\.?[0-9]+)mu"`)

func normalizeSpace(attr []byte) []byte {
	v, err := strconv.ParseFloat(string(attr[len(` width="`):len(attr)-3]), 64)
	if err != nil {
		return attr
	}
	return []byte(` width="` + strconv.FormatFloat(v/18, 'f', 6, 64) + `em"`)
}

// MathML produces Presentation MathML. Untie generates all tags and escapes
// user text. Convert TeX math units to lengths understood by both renderers.
func MathML(raw string, display, typst bool) ([]byte, error) {
	if len(raw) > limits.MaxSourceBytes || !utf8.ValidString(raw) {
		return nil, errors.New("MATH_LIMIT")
	}
	mode, dialect := untie.Inline, untie.TeX
	name, src, offset := "LaTeX", raw, 0
	if display {
		mode = untie.Display
	}
	if typst {
		dialect, name = untie.Typst, "Typst"
		var err error
		src, offset, err = typstSource(raw)
		if err != nil {
			return nil, err
		}
	}
	e := untie.Parse(src, dialect, mode, untie.ParseOptions{Limits: limits})
	if e.HasErrors() {
		for _, d := range e.Diagnostics() {
			if d.Severity != source.SeverityError {
				continue
			}
			a, b := d.Range.Start, d.Range.End
			if !d.Range.IsValidFor(len(src)) || d.Range.IsDetached() {
				a, b = 0, 0
			}
			return nil, &Error{name, offset + utf8.RuneCountInString(src[:a]), src[a:b], d.Message}
		}
		return nil, errors.New("MATH_INVALID")
	}
	f, err := e.RootSnapshot()
	if err != nil {
		return nil, err
	}
	out, err := mathml.Marshal(context.Background(), f, mode, mathml.Options{Limits: limits, MaxOutputBytes: 4 << 20})
	if err != nil {
		return nil, err
	}
	return muWidth.ReplaceAllFunc(out, normalizeSpace), nil
}
