//go:build !js

// Package lessonpacks resolves the compatibility names for old host commands.
// This package has no embedded data or automatic network fallback.
package lessonpacks

import (
	"context"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
)

func Localized(slug, id, lang, format string) (any, error) {
	key := "org.deziro." + slug
	s, err := pkgmanager.User().Open(context.Background(), key, nil, dzsp.DataOnly())
	if err != nil {
		if contract.Code(err) == "missing_dependency" || contract.Code(err) == "missing_package" {
			return nil, Missing(slug)
		}
		return nil, err
	}
	defer s.Close()
	a, err := s.Package.Localized(id, lang)
	if err != nil {
		return nil, err
	}
	if a.Format != format {
		return nil, contract.Error("invalid_input", id, "incompatible example format")
	}
	return a.Locales[lang], nil
}
