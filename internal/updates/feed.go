// Package updates obtains platform manifests without using the GitHub API.
// Metadata is signed separately from the archive signature MyGo verifies.
package updates

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/netproxy"
)

const AppID = "io.github.qiyuanhuakai.deziroslides"
const Repo = "qiyuanhuakai/deziroslides"
const Releases = "https://github.com/" + Repo + "/releases"

//go:embed public.key.txt
var key string

func PublicKey() ed25519.PublicKey {
	b, e := base64.StdEncoding.DecodeString(strings.TrimSpace(key))
	if e != nil || len(b) != ed25519.PublicKeySize {
		panic("update key")
	}
	return b
}

type Manifest struct {
	Target     string `json:"target"`
	Version    string `json:"version"`
	Date       string `json:"date"`
	Notes      string `json:"notes"`
	URL        string `json:"url"`
	Size       int64  `json:"size"`
	SHA256     string `json:"sha256"`
	Signature  string `json:"signature"`
	Signature2 string `json:"signature2,omitempty"`
	Proof      string `json:"proof,omitempty"`
}

// Message preserves the original metadata proof for older clients. MyGo's
// separate file signature binds the app, archive kind, target, version and
// digest. It is mandatory for every new release even if the proof is valid.
func (m Manifest) Message() []byte {
	m.Proof, m.Signature2 = "", ""
	b, _ := json.Marshal(m)
	return b
}

// Match mygo/internal/update.File.Statement for a full archive (empty From).
// The native updater integration test exercises this against the linked MyGo.
func (m Manifest) archiveStatement(digest []byte) []byte {
	return fmt.Appendf(nil, "mygo-update-file-2\napp %s\nkind archive\ntarget %s\nversion %s\nfrom \nsha256 %x\n", AppID, m.Target, m.Version, digest)
}

func (m *Manifest) Sign(key ed25519.PrivateKey, digest [sha256.Size]byte) {
	sign := func(msg []byte) string { return base64.StdEncoding.EncodeToString(ed25519.Sign(key, msg)) }
	m.SHA256 = hex.EncodeToString(digest[:])
	m.Signature = sign(digest[:])
	m.Signature2 = sign(m.archiveStatement(digest[:]))
	m.Proof = sign(m.Message())
}

// Only these already-published archives predate the second signature.
var legacyVersion = regexp.MustCompile(`^0\.(0\.[12]|1\.[01]|2\.[0-8]|3\.[0-6])$`)

var releaseVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-rc\.[1-9][0-9]{0,3})?$`)

func ValidVersion(ver string) bool { return releaseVersion.MatchString(ver) }
func (m Manifest) Verify(target string, pub ed25519.PublicKey) error {
	proof, e := base64.StdEncoding.DecodeString(m.Proof)
	if e != nil || len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, m.Message(), proof) {
		return errors.New("invalid update manifest signature")
	}
	if m.Target != target || !ValidVersion(m.Version) || m.Size <= 0 || m.Size > 1<<30 || len(m.SHA256) != 64 || m.Signature == "" || !secure(m.URL) {
		return errors.New("invalid update metadata")
	}
	digest, e := hex.DecodeString(m.SHA256)
	if e != nil || hex.EncodeToString(digest) != m.SHA256 {
		return errors.New("invalid update digest")
	}
	sig, e := base64.StdEncoding.DecodeString(m.Signature)
	if e != nil || !ed25519.Verify(pub, digest, sig) {
		return errors.New("invalid update archive signature")
	}
	if m.Signature2 == "" && legacyVersion.MatchString(m.Version) {
		return nil
	}
	sig, e = base64.StdEncoding.DecodeString(m.Signature2)
	if e != nil || !ed25519.Verify(pub, m.archiveStatement(digest), sig) {
		return errors.New("invalid MyGo update signature2")
	}
	return nil
}
func secure(addr string) bool {
	u, e := url.Parse(addr)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}

type Source struct {
	target string
	key    ed25519.PublicKey
	client *http.Client
	bases  []string
	mirror string
}

func New() *Source {
	bases := []string{Releases + "/latest/download", "https://raw.githubusercontent.com/" + Repo + "/updates", "https://cdn.jsdelivr.net/gh/" + Repo + "@updates"}
	mirror := strings.TrimRight(os.Getenv("DEZIROSLIDES_UPDATE_BASE"), "/")
	if secure(mirror) {
		bases = append([]string{mirror}, bases...)
	} else {
		mirror = ""
	}
	client := &http.Client{Transport: netproxy.Transport(), Timeout: 5 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if !secure(req.URL.String()) || len(via) > 8 {
			return errors.New("update redirect refused")
		}
		return nil
	}}
	return &Source{runtime.GOOS + "-" + runtime.GOARCH, PublicKey(), client, bases, mirror}
}
func (s *Source) fetch(ctx context.Context, addr string) (io.ReadCloser, error) {
	if !secure(addr) {
		return nil, errors.New("HTTPS required")
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "DeziroSlides-Updater")
	req.Header.Set("Cache-Control", "no-cache")
	resp, e := s.client.Do(req)
	if e != nil {
		return nil, e
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("update feed: HTTP %d", resp.StatusCode)
	}
	return resp.Body, nil
}
func (s *Source) read(ctx context.Context, base string) (Manifest, error) {
	var m Manifest
	ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	b, e := s.fetch(ctx, base+"/update-"+s.target+".json")
	if e != nil {
		return m, e
	}
	defer b.Close()
	raw, e := io.ReadAll(io.LimitReader(b, (1<<20)+1))
	if e != nil {
		return m, e
	}
	if len(raw) > 1<<20 {
		return m, errors.New("oversize manifest")
	}
	if e = json.Unmarshal(raw, &m); e != nil {
		return m, e
	}
	return m, m.Verify(s.target, s.key)
}
func (s *Source) Manifest(ctx context.Context, allowPrereleases bool) (io.ReadCloser, error) {
	var errs []error
	for _, base := range s.bases {
		m, e := s.read(ctx, base)
		if e == nil && !allowPrereleases && strings.Contains(m.Version, "-rc.") {
			e = errors.New("update feed: release candidate skipped on the stable channel")
		}
		if e == nil {
			data, _ := json.Marshal(m)
			return io.NopCloser(bytes.NewReader(data)), nil
		}
		errs = append(errs, e)
		if ctx.Err() != nil {
			break
		}
	}
	return nil, errors.Join(errs...)
}
func (s *Source) Open(ctx context.Context, addr string) (io.ReadCloser, error) {
	if s.mirror != "" {
		if b, e := s.fetch(ctx, s.mirror+"/"+addr[strings.LastIndex(addr, "/")+1:]); e == nil {
			return b, nil
		}
	}
	return s.fetch(ctx, addr)
}
