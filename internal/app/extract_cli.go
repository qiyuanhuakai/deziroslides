package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/extract"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func extractCLI(ctx context.Context, src string, flags fileFlags, enc *json.Encoder) error {
	dst := flags["out"]
	dry := flags["dry-run"] != ""
	if (!dry || dst != "") && !strings.EqualFold(filepath.Ext(dst), ".dzsp") || flags["component"] == "" {
		return contract.Error("invalid_input", "extract", "use --component KEY and --dry-run or --out FILE.dzsp")
	}
	if !dry {
		before, err := dzs.Baseline(dst)
		if err != nil {
			return err
		}
		if before.Exists() || dzs.SamePath(src, dst) {
			return outputProblem("CONFLICT")
		}
	}
	p, err := store.OpenProject(src, true)
	if err != nil {
		return err
	}
	if a := p.Origin.Container.Archive; a != nil {
		defer a.Close()
	}
	var st store.Store
	st.Adopt(p)
	raw, report, err := extract.Build(ctx, st.Read(), extract.Request{
		Scene: flags["scene"], Component: flags["component"], Static: flags["static"] != "", Dry: dry, Generators: flags["allow-generator"] != "",
		Options: compose.Local(), Preview: sampleThumbnail,
	})
	if err != nil {
		return err
	}
	if !dry {
		if err = writePackageResult(ctx, dst, raw); err != nil {
			return err
		}
		report.Written = true
	}
	return enc.Encode(report)
}

func sampleThumbnail(ctx context.Context, p *store.Plan) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	_, r, err := stage.Offscreen(p)
	if err != nil {
		return nil, err
	}
	defer r.Release()
	ev, err := stage.NewEvaluator(p)
	if err != nil {
		return nil, err
	}
	i := len(p.Steps)
	f, err := ev.Sample(i, float64(p.At(i).Duration), O{"preview": true})
	if err != nil {
		return nil, err
	}
	if f == nil {
		return nil, contract.Error("not_portable", "preview", "sample cannot be rendered in isolation")
	}
	if reason := r.Check(f); reason != nil {
		return nil, contract.Error("not_portable", "preview."+reason.ID, reason.Code+" "+reason.Detail)
	}
	return encodePNG(r.Render(&stage.Delta{Frame: *f}, 640, 360))
}
