package stage

import (
	rt "github.com/egoist/mygo/ui/richtext"
	"golang.org/x/net/html"
	"slices"
	"strconv"
	"strings"
)

type paragraphPart struct {
	id, level string
	lines     int
}

// Keep the visible paragraph and its animation key separate. HTML list
// markers and rich text formatting are painted, never hashed as content.
func paragraphParts(raw, kind string) []paragraphPart {
	parts := []paragraphPart{}
	seen := map[string]int{}
	appendPart := func(text, id string, level, lines int) {
		if id == "" {
			id = paragraphKey(text)
		}
		n := seen[id]
		seen[id]++
		parts = append(parts, paragraphPart{id + "." + strconv.Itoa(n), "level" + strconv.Itoa(level), max(1, lines)})
	}
	if kind == "markdown" {
		for _, p := range rt.ParseMarkdown(raw).Paragraphs() {
			var text strings.Builder
			for _, run := range p.Runs {
				text.WriteString(run.Text)
			}
			appendPart(text.String(), "", p.Style.Indent, 1)
		}
		return parts
	}
	if !strings.ContainsAny(raw, "<&") {
		appendPart(raw, "", 0, 1+strings.Count(raw, "\n"))
		return parts
	}
	root, err := html.Parse(strings.NewReader(raw))
	if err != nil {
		appendPart(raw, "", 0, 1)
		return parts
	}
	type block struct {
		node         *html.Node
		text         strings.Builder
		level, lines int
		id           string
		nested       bool
	}
	var blocks, open []*block
	var flat block
	level := 0
	for node := range root.Descendants() {
		if node.Type != html.ElementNode && node.Type != html.TextNode {
			continue
		}
		for len(open) > 0 && open[len(open)-1].node != node.Parent {
			parent := node.Parent
			for parent != nil && parent != open[len(open)-1].node {
				parent = parent.Parent
			}
			if parent != nil {
				break
			}
			if open[len(open)-1].node.Data == "li" {
				level--
			}
			open = open[:len(open)-1]
		}
		if node.Type == html.TextNode {
			flat.text.WriteString(node.Data)
			for _, p := range open {
				p.text.WriteString(node.Data)
			}
			if len(open) > 0 {
				open[len(open)-1].lines += strings.Count(node.Data, "\n")
			}
			continue
		}
		if node.Data == "br" {
			flat.lines++
			if len(open) > 0 {
				open[len(open)-1].lines++
			}
			continue
		}
		if !slices.Contains([]string{"p", "li", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "pre"}, node.Data) {
			continue
		}
		if node.Data == "p" {
			for _, p := range open {
				if p.node.Data == "blockquote" {
					p.nested = true
				}
			}
			if level > 0 {
				continue
			}
		}
		p := &block{node: node, level: level}
		for _, a := range node.Attr {
			if a.Key == "data-paragraph-id" {
				p.id = a.Val
			}
		}
		if node.Data == "li" {
			level++
		}
		blocks = append(blocks, p)
		open = append(open, p)
	}
	for _, p := range blocks {
		if !p.nested {
			appendPart(p.text.String(), p.id, p.level, 1+p.lines)
		}
	}
	if len(parts) == 0 {
		appendPart(flat.text.String(), "", 0, 1+flat.lines+strings.Count(flat.text.String(), "\n"))
	}
	return parts
}

func ParagraphIDs(raw, kind string) (ids, levels []string) {
	for _, p := range paragraphParts(raw, kind) {
		ids = append(ids, p.id)
		if !slices.Contains(levels, p.level) {
			levels = append(levels, p.level)
		}
	}
	return
}
