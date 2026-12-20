//go:build !windows

package fontlist

import "github.com/adrg/sysfont"

func linkedFonts() []*sysfont.Font { return nil }
