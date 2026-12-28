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

type testNumbers []float64

func (n testNumbers) NumberCount() int       { return len(n) }
func (n testNumbers) NumberAt(i int) float64 { return n[i] }

func TestNativeBuffersKeepPrecisionAndIsolation(t *testing.T) {
	bundle := Bundle("series.js", `export function bind(input,values) {
   const a=new Float64Array(values[0]), b=new Float64Array(values[1]);
   return ()=>JSON.stringify([a.length,a[0]++,a[1],a[2],b[0]]);
 }`)
	source := testNumbers{1, -123.125, 1.0000000000000002}
	for range 2 {
		vm, err := bundle.BindNumbers([]byte("{}"), []NumberList{source, source})
		if err != nil {
			t.Fatal(err)
		}
		for i := 1; i <= 2; i++ {
			raw, err := vm.Call()
			if err != nil || string(raw) != fmt.Sprintf("[3,%d,-123.125,1.0000000000000002,1]", i) {
				t.Fatal(string(raw), err)
			}
		}
		if source[0] != 1 {
			t.Fatal("viewer changed host data")
		}
	}
}
