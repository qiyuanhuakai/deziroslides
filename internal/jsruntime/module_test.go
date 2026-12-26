package jsruntime

import (
	"encoding/json"
	"fmt"
	"github.com/MoeForge/moejs"
	"sync"
	"testing"
)

func TestIndependentRuntimes(t *testing.T) {
	module := Bundle("test.js", `export function bind(input){
        let n=0;
        const spec=JSON.parse(input);
        return s=>JSON.stringify([spec.text,++n,s,typeof require,typeof fetch,typeof setTimeout]);
    }`)
	var wg sync.WaitGroup
	for id := range 24 {
		wg.Go(func() {
			text := fmt.Sprintf("讲解%d 😀 • '\"; throw Error('inert')", id)
			data, _ := json.Marshal(map[string]string{"text": text})
			rt, err := module.Bind(data)
			if err != nil {
				t.Error(err)
				return
			}
			for n := 1; n <= 8; n++ {
				result, err := rt.Call(moejs.String("🧑‍💻"))
				want, _ := json.Marshal([]any{text, n, "🧑‍💻", "undefined", "undefined", "undefined"})
				if err != nil || string(result) != string(want) {
					t.Errorf("got %s, error %v", result, err)
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestNoDynamicCodeAndStrictContract(t *testing.T) {
	for _, source := range []string{
		"let :: bad",
		"export const bind = 0",
		"export function bind(){return 1}",
		"export function bind(){return s => (0,eval)(s)}",
		"export function bind(){return s => Function(s)()}",
		"export function bind(){return () => ({})}",
	} {
		m := Bundle("fixture.js", source)
		rt, e := m.Bind(nil)
		if e == nil {
			_, e = rt.Call(moejs.String("'dynamic'"))
		}
		if e == nil {
			t.Fatal("accepted invalid module", source)
		}
	}
}
