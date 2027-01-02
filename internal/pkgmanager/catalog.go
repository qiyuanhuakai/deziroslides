package pkgmanager

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/url"
	"slices"
	"time"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
)

// A signed catalogue authorizes provenance only. Script approval always
// remains a separate, exact decision. A caller supplies its own trust root.
type Catalog struct {
	Format   string    `json:"format"`
	Sequence uint64    `json:"sequence"`
	Expires  int64     `json:"expires"`
	Entries  []Release `json:"entries"`
}
type Release struct {
	Package  core.Identity `json:"package"`
	Origin   string        `json:"origin"`
	Bytes    int           `json:"bytes"`
	Requires []string      `json:"requires,omitempty"`
}
type Signed struct {
	Catalog   Catalog `json:"catalog"`
	Signature []byte  `json:"signature"`
}

func (c Catalog) Message() []byte {
	b, _ := json.Marshal(c)
	return append([]byte("DeziroSlides DZSP catalog v1\n"), b...)
}
func (c Signed) Verify(key ed25519.PublicKey, minimum uint64, now time.Time) error {
	invalid := func(msg string) error { return contract.Error("invalid_package", "catalog", msg) }
	data := c.Catalog
	if data.Format != "dzsp.catalog.v1" || data.Sequence < minimum || data.Sequence == 0 || data.Expires <= now.Unix() || len(data.Entries) == 0 || len(data.Entries) > 4096 {
		return invalid("unknown, expired or stale package index")
	}
	if len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, data.Message(), c.Signature) {
		return invalid("index signature mismatch")
	}
	seen := map[string]bool{}
	for _, item := range data.Entries {
		u, err := url.Parse(item.Origin)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || !item.Package.Valid() || item.Bytes <= 0 || item.Bytes > 128<<20 {
			return invalid("invalid release identity or origin")
		}
		id := item.Package.ID + "@" + item.Package.Version
		if seen[id] {
			return invalid("duplicate package release")
		}
		seen[id] = true
	}
	return nil
}

// InstallSigned accepts already-downloaded bytes. It cannot install any
// other package or grant code permission under the same index signature.
func (m Manager) InstallSigned(ctx context.Context, raw []byte, c Signed, key ed25519.PublicKey, minSequence uint64) (Record, error) {
	rec, err := m.VerifySigned(ctx, raw, c, key, minSequence)
	if err != nil {
		return Record{}, err
	}
	return m.install(ctx, raw, Verified, &rec.Package)
}

// VerifySigned is a read-only review. InstallSigned repeats the check on
// commit so a stale or expired signature cannot authorize new bytes.
func (m Manager) VerifySigned(ctx context.Context, raw []byte, c Signed, key ed25519.PublicKey, minSequence uint64) (Record, error) {
	if err := c.Verify(key, minSequence, time.Now()); err != nil {
		return Record{}, err
	}
	hash := contract.Digest(raw)
	for _, r := range c.Catalog.Entries {
		if r.Package.SHA256 != hash || len(raw) != r.Bytes {
			continue
		}
		rec, err := m.Verify(ctx, raw)
		if err != nil {
			return Record{}, err
		}
		if rec.Package == r.Package && slices.Equal(r.Requires, rec.Requires) {
			rec.Source = Verified
			return rec, nil
		}
	}
	return Record{}, contract.Error("invalid_package", "catalog", "unlisted package, digest or capability mismatch")
}
