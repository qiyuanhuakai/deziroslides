package exporter

import (
	"strings"
	"testing"
	"time"
)

func TestOfficeFields(t *testing.T) {
	slide := &officeSlide{n: 2, ratio: 9525}
	v := officeTimeRuns([]OfficeRun{{Text: "Time {datetime} | {time:seconds}", Family: "Test", Bold: true}}, time.Date(2027, 1, 2, 3, 4, 5, 0, time.Local))
	xml := ""
	for _, r := range v {
		xml += slide.run(r, 1, 1)
	}
	if strings.Count(xml, "<a:fld ") != 3 || !strings.Contains(xml, `type="datetime10"`) || !strings.Contains(xml, `type="datetime1"`) || !strings.Contains(xml, "03:04:05") || strings.Contains(xml, "{time") {
		t.Fatal(xml)
	}
}
