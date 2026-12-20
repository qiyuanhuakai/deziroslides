// Command conformance supplies canonical Go snapshots and compact rendering
// plans to the TypeScript and offline browser suites.
package main

import (
	"encoding/json"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"os"
)

func main() {
	var cases []store.O
	if e := json.NewDecoder(os.Stdin).Decode(&cases); e != nil {
		panic(e)
	}
	for _, c := range cases {
		p, e := store.Compile(store.Obj(c["document"]))
		if e != nil {
			c["failure"] = e
			continue
		}
		c["plan"] = p
		states := []store.O{}
		for i := 0; i <= len(p.Steps); i++ {
			s := p.At(i)
			states = append(states, store.O{"P": s.P, "S": s.S})
		}
		c["states"] = states
	}
	if e := json.NewEncoder(os.Stdout).Encode(cases); e != nil {
		panic(e)
	}
}
