package pkgmanager

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
)

// PublicFiles is for human review only. Read these three untrusted files
// as inert text with a data-only handle. This never grants execution.
type PublicFiles struct {
	Package    core.Identity   `json:"package"`
	Handler    string          `json:"handler"`
	License    string          `json:"license"`
	Definition json.RawMessage `json:"definition"`
	Source     string          `json:"untrusted_public_source"`
}

func ReviewControl(p *dzsp.Package, manifest dzsp.Manifest, id string) (PublicFiles, error) {
	i := slices.IndexFunc(manifest.Exports, func(x dzsp.Export) bool { return x.ID == id && x.Kind == "handler" })
	if i < 0 {
		return PublicFiles{}, missing(id)
	}
	h := manifest.Exports[i]
	license, err := p.Read(manifest.LicenseFile)
	if err != nil {
		return PublicFiles{}, err
	}
	data, err := p.Read(h.Definition)
	if err != nil {
		return PublicFiles{}, err
	}
	src, err := p.Read(h.Path)
	if err != nil {
		return PublicFiles{}, err
	}
	return PublicFiles{p.Identity(), id, string(license), data, string(src)}, nil
}

func (m Manager) PlaybackFiles(ctx context.Context, ref string) (PublicFiles, error) {
	name, id, err := Split(ref)
	if err != nil {
		return PublicFiles{}, err
	}
	s, err := m.Open(ctx, name, nil, dzsp.DataOnly())
	if err != nil {
		return PublicFiles{}, err
	}
	defer s.Close()
	mf, err := s.Package.Manifest()
	if err != nil {
		return PublicFiles{}, err
	}
	for _, x := range mf.Exports {
		if x.ID == id && x.Playback != "" {
			return ReviewControl(s.Package, mf, x.Playback)
		}
	}
	return PublicFiles{}, contract.Error("missing_export", ref, "select a component with a playback handler")
}
