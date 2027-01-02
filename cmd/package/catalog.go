package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/updates"
)

// A separately signed index authenticates exactly the files offered for
// optional import. The installer and updater never install these bytes.
func catalogEntries(version, dir string) ([]pkgmanager.Release, error) {
	if !updates.ValidVersion(version) {
		return nil, fmt.Errorf("invalid catalog release")
	}
	lines, err := os.ReadFile("packaging/packages.txt")
	if err != nil {
		return nil, err
	}
	var entries []pkgmanager.Release
	for _, line := range strings.Split(strings.TrimSpace(string(lines)), "\n") {
		cols := strings.Fields(line)
		if len(cols) != 2 || !contract.Key(cols[1]) {
			return nil, fmt.Errorf("invalid package listing")
		}
		name := cols[1] + ".dzsp"
		raw, err := pkgmanager.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		r, err := (pkgmanager.Manager{}).Verify(context.Background(), raw)
		if err != nil {
			return nil, err
		}
		if r.Package.ID != "org.deziro."+cols[1] {
			return nil, fmt.Errorf("unexpected identity in %s", name)
		}
		entries = append(entries, pkgmanager.Release{Package: r.Package, Origin: updates.Releases + "/download/v" + version + "/" + name, Bytes: len(raw), Requires: r.Requires})
	}
	return entries, nil
}

func signCatalog(version, dir string, key ed25519.PrivateKey, now time.Time) ([]byte, error) {
	entries, err := catalogEntries(version, dir)
	if err != nil {
		return nil, err
	}
	c := pkgmanager.Catalog{Format: "dzsp.catalog.v1", Sequence: uint64(now.Unix()), Expires: now.AddDate(1, 0, 0).Unix(), Entries: entries}
	v := pkgmanager.Signed{Catalog: c, Signature: ed25519.Sign(key, c.Message())}
	if err = v.Verify(key.Public().(ed25519.PublicKey), 1, now); err != nil {
		return nil, err
	}
	return json.MarshalIndent(v, "", "  ")
}
func verifyCatalog(version, dir string, key ed25519.PublicKey) error {
	b, err := os.ReadFile(filepath.Join(dir, "packages.json"))
	if err != nil {
		return err
	}
	var v pkgmanager.Signed
	if err = contract.Decode(b, &v, 8<<20); err != nil {
		return err
	}
	// Audit the signature as of issuance, even for archived release files.
	// Installation separately enforces the current validity window.
	if err = v.Verify(key, 1, time.Unix(int64(v.Catalog.Sequence), 0)); err != nil {
		return err
	}
	entries, err := catalogEntries(version, dir)
	if err != nil {
		return err
	}
	expected := v.Catalog
	expected.Entries = entries
	if !bytes.Equal(expected.Message(), v.Catalog.Message()) {
		return fmt.Errorf("extension release entries differ from the signed list")
	}
	return nil
}
