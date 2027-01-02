// Command replay reads a pure scene from stdin. Its only dependency on the
// authoring application is the public, portable core.
package main

import (
	"context"
	"fmt"
	"github.com/qiyuanhuakai/deziroslides/core"
	"io"
	"log"
	"os"
	"strings"
)

func main() {
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, core.MaxBytes+1))
	if err != nil {
		log.Fatal(err)
	}
	s, err := core.Decode(context.Background(), raw)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	for _, n := range []int{0, 1, s.Steps(), 1, 0} {
		f, err := s.Step(n)
		if err != nil {
			log.Fatal(err)
		}
		if f.Active("scores") {
			value, present := f.Cell("scores", "y3", "x4")
			if !present {
				value = "pending"
			}
			fmt.Printf("%d=%v/%d\n", n, value, len(f.Visits("scores")))
			continue
		}
		var visible []string
		for _, id := range f.IDs() {
			if p, ok := f.Pose(id); ok && p.Visible {
				visible = append(visible, p.Text)
			}
		}
		fmt.Printf("%d=[%s]\n", n, strings.Join(visible, ","))
	}
}
