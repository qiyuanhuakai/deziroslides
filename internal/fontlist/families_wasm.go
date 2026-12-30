package fontlist

// Do not enumerate host fonts in a browser. Embedded faces are still
// inspected by Inspector, with system fallback left to the renderer.
func systemFonts() ([]string, map[string][]*face) { return nil, nil }
func Installed() []string                         { return nil }
