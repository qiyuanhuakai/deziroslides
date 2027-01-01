package trajectory_test

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

func TestDensePathsMatchBothWireFormats(t *testing.T) {
	nums := []float64{0, math.Copysign(0, -1), 1e-6, -1e-6, 1e-7, -1e-9, 1e-90, -1e-145, math.SmallestNonzeroFloat64, math.Pi, 1e7, -1e7, 1, 0.1, 7.1, -11.625}
	for _, fields := range []string{"xy", "txyz", "htwxy", "htwxyz"} {
		t.Run(fields, func(t *testing.T) {
			rows := make([]any, len(nums))
			for i, n := range nums {
				o := map[string]any{}
				for _, k := range fields {
					switch k {
					case 't':
						o[string(k)] = float64(i) / float64(len(nums)-1)
					case 'h', 'w':
						o[string(k)] = math.Abs(n)
					default:
						o[string(k)] = n
					}
				}
				rows[i] = o
			}
			p := trajectory.Pack(rows)
			if p == nil || p.Len() != len(rows) || p.Fields() != fields || !reflect.DeepEqual(rows, p.JSONList()) {
				t.Fatal("lossy packed path")
			}
			for name, marshal := range map[string]func(any) ([]byte, error){"JSON": json.Marshal, "DZS": dzs.Marshal} {
				want, err := marshal(rows)
				if err != nil {
					t.Fatal(err)
				}
				got, err := marshal(p)
				if err != nil || !bytes.Equal(want, got) {
					t.Fatalf("%s differs: %v\n%s\n%s", name, err, want, got)
				}
			}
			rows[0].(map[string]any)["x"] = 12.
			p.JSONList()[1].(map[string]any)["y"] = 77.
			if p.JSONList()[0].(map[string]any)["x"] != 0. || p.JSONList()[1].(map[string]any)["y"] != 0. {
				t.Fatal("mutable source alias")
			}
		})
	}
}
func TestDensePathsRetainFallback(t *testing.T) {
	for _, item := range []any{
		nil, "x", map[string]any{"x": 1.}, map[string]any{"x": 1., "y": 0., "x-custom": "ok"}, map[string]any{"x": 10., "y": 1., "t": 1.01},
		map[string]any{"x": -1e7 - 1, "y": 0.}, map[string]any{"x": 1., "y": math.NaN()}, map[string]any{"x": math.Inf(1), "y": 0.},
		map[string]any{"x": "1", "y": 0.}, map[string]any{"x": 1., "y": 0., "h": -1.},
	} {
		rows := make([]any, 32)
		for i := range rows {
			rows[i] = item
		}
		if trajectory.Pack(rows) != nil {
			t.Fatalf("unexpected compact value %#v", item)
		}
	}
}

func TestBorrowedVerticesAsSources(t *testing.T) {
	xy := func(a float64) *trajectory.Path {
		return trajectory.ReadVertices(2, func(i, j int) (byte, float64, bool) { return "xy"[j], a, true })
	}
	a, b := xy(0), xy(1)
	var slot trajectory.Output
	mid := slot.Interpolate(a, b, .5)
	from := slot.Interpolate(mid, b, .5)
	to := slot.Interpolate(a, mid, .5)
	if a.At(0, 0) != 0 || b.At(0, 0) != 1 || mid.At(0, 0) != .5 || from.At(0, 0) != .75 || to.At(0, 0) != .25 {
		t.Fatal("an interpolation changed its input")
	}
}
