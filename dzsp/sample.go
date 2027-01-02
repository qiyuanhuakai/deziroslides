package dzsp

import (
	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
)

// Sample returns independently owned, validated example inputs or an empty
// record if none were declared. It never consults a user's presentation and
// never invokes a generator. Call Input.Resolve for the effective defaults.
func (p *Package) Sample(id string) (core.Object, error) {
	s := p.current.Load()
	if s == nil {
		return nil, closed()
	}
	for _, item := range s.items {
		if item.desc.ID != id {
			continue
		}
		if item.meta.Sample == "" {
			return core.Object{}, nil
		}
		var result core.Object
		if err := contract.Decode(s.files[item.meta.Sample], &result, 6<<20); err != nil {
			return nil, err
		}
		return result, nil
	}
	return nil, bad(id, "export not found")
}
