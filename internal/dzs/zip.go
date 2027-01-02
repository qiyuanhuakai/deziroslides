package dzs

import (
	"archive/zip"
	"io"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/archivecheck"
)

var (
	numbered      = regexp.MustCompile(`^(slides|scenes|datasets)/([0-9]{8})\.msgpack$`)
	thumbnail     = regexp.MustCompile(`^previews/slides/([0-9]{8})\.webp$`)
	mediaName     = regexp.MustCompile(`^assets/sha256/([a-f0-9]{2})/([a-f0-9]{64})$`)
	extensionName = regexp.MustCompile(`^extensions/[a-z0-9][a-z0-9_.-]*(/[a-z0-9][a-z0-9_.-]*)+$`)
	digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
	reserved      = regexp.MustCompile(`^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\.|$)`)
)

func safeName(n string) bool {
	if n == Manifest || n == Document || n == Cover {
		return true
	}
	if len(n) > 1024 || !filepath.IsLocal(n) {
		return false
	}
	if x := numbered.FindStringSubmatch(n); x != nil {
		return x[2] != "00000000"
	}
	if x := thumbnail.FindStringSubmatch(n); x != nil {
		return x[1] != "00000000"
	}
	if x := mediaName.FindStringSubmatch(n); x != nil {
		return x[1] == x[2][:2]
	}
	if !extensionName.MatchString(n) {
		return false
	}
	for _, s := range strings.Split(n, "/") {
		if len(s) > 255 || strings.HasSuffix(s, ".") || reserved.MatchString(s) {
			return false
		}
	}
	return true
}

func checkZIP(r io.ReaderAt, size int64, l Limits) (map[string]*zip.File, error) {
	files, err := archivecheck.Open(r, size, archivecheck.Limits{Entries: l.Entries, Directory: l.Directory, Total: l.Total, Ratio: l.Ratio, RatioThreshold: l.RatioThreshold, FirstStored: Manifest, SafeName: safeName, Size: l.size})
	if e, ok := err.(*archivecheck.Error); ok {
		switch e.Kind {
		case "unsafe":
			return nil, unsafePath()
		case "limit":
			return nil, limit(e.Name)
		default:
			return nil, invalid(e.Name)
		}
	}
	return files, err
}
