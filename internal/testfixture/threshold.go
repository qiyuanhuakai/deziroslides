// Package testfixture contains generated control data for test hosts only.
package testfixture

import (
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
)

// Threshold has a manually enumerable reference result. No author script
// or generator is needed to consume the saved fallback.
func Threshold() reaction.Definition {
	const source = `local function update(input, state, event)
    local alpha, n = {}, 0
    for i, value in ipairs(input.values) do
        local visible = value >= event.value
        alpha[i] = visible and 1 or 0.2
        if visible then n = n + 1 end
    end
    return { state = { threshold = event.value },
             patch = { ["points.opacity"] = alpha, ["summary.count"] = n } }
end
return { update = update }`
	const key = "threshold.changed"
	number := contract.Range(0, 10)
	return reaction.Definition{
		Capability: reaction.Capability, ID: "threshold-view", Instance: "plot", Revision: "r1", Mode: "reactive", Entry: "update", Public: true, Seed: 41,
		Source: source, SHA256: contract.Digest([]byte(source)), Fallback: "saved-state",
		Input:       contract.Object{"values": []any{2., 5., 8.}},
		InputSchema: contract.Record(map[string]contract.Schema{"values": contract.Array(number, 3, 3)}),
		StateSchema: contract.Record(map[string]contract.Schema{"threshold": number}),
		Events:      map[string]reaction.Trigger{key: {Label: "Threshold", Value: number, Initial: 5., Step: .1, Kind: "absolute", Latest: true}},
		Outputs:     map[string]reaction.Slot{"points.opacity": {Members: []string{"a", "b", "c"}, Column: true, Property: "opacity"}, "summary.count": {Members: []string{"total"}, Property: "count"}},
		Initial:     reaction.Result{State: contract.Object{"threshold": 5.}, Patch: contract.Object{"points.opacity": []any{.2, 1., 1.}, "summary.count": 2.}},
	}
}
