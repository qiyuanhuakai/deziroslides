package store

import (
	"strings"
	"time"
)

// Only explicit fields are live. The authored text is always the template,
// never the wall clock from an autosave, a CI build or a presentation.
func TimeInterval(template string) time.Duration {
	if strings.Contains(template, "{time:seconds}") {
		return time.Second
	}
	if strings.Contains(template, "{time}") || strings.Contains(template, "{date}") || strings.Contains(template, "{datetime}") {
		return time.Minute
	}
	return 0
}
func FormatTimeFields(template string, when time.Time) string {
	date := when.Format("2006-01-02")
	clock := when.Format("15:04")
	return strings.NewReplacer("{date}", date, "{time}", clock, "{time:seconds}", when.Format("15:04:05"), "{datetime}", date+" "+clock).Replace(template)
}
func PageTemplate(s string) bool {
	return strings.Contains(s, "{page}") || strings.Contains(s, "{page:02}")
}
func FieldElements(master O) []O {
	var out []O
	for _, v := range List(master["elements"]) {
		o := Obj(v)
		if s := Str(o["content"]); o["type"] == "text" && (PageTemplate(s) || TimeInterval(s) > 0 || o["x-masterField"] == true) {
			out = append(out, o)
		}
	}
	return out
}
