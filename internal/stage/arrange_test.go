package stage

import (
	"context"
	"errors"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"testing"
)

func TestArrange(t *testing.T) {
	type o = store.O
	req := o{"nodes": []o{{"id": "A", "x": 10, "y": 20, "w": 60, "h": 42}, {"id": "B", "x": 10, "y": 20, "w": 60, "h": 42}}, "edges": []o{{"from": "A", "to": "B"}}, "width": 640, "height": 480}
	for _, algo := range []string{"dagre", "force"} {
		t.Run(algo, func(t *testing.T) {
			req["algo"] = algo
			got, err := Arrange(t.Context(), req)
			if err != nil || len(got) != 2 || got[0]["id"] != "A" || got[1]["id"] != "B" || got[0]["x"] == got[1]["x"] && got[0]["y"] == got[1]["y"] {
				t.Fatal(got, err)
			}
			if algo == "dagre" && store.Num(got[0]["x"], 0) >= store.Num(got[1]["x"], 0) {
				t.Fatal(got)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Arrange(ctx, req); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
