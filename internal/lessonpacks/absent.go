//go:build js

package lessonpacks

// Audiences only consume the prepared result.
func Localized(slug, id, lang, format string) (any, error) { return nil, Missing(slug) }
