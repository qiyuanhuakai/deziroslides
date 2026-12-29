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
	"golang.org/x/mod/semver"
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
	// RunningVersion lets the app distinguish a useful stable fallback
	// from an incomplete check that would otherwise say "up to date".
	RunningVersion string
	target         string
	key            ed25519.PublicKey
	client         *http.Client
	bases          []string
	preview        []string
	mirror         string
}

var ErrPreviewUnavailable = errors.New("no verified preview manifest available")

const (
	Stable  = "stable"
	Preview = "preview"
)

// Channel keeps an explicit choice across upgrades. A new installation
// follows the build it came from. Unrecognized preferences fail closed.
func Channel(saved, build string) string {
	build = strings.TrimPrefix(build, "v")
	if saved == Preview || saved == "" && ValidVersion(build) && strings.Contains(build, "-rc.") {
		return Preview
	}
	return Stable
}

func New() *Source {
	const raw = "https://raw.githubusercontent.com/" + Repo + "/updates"
	const cdn = "https://cdn.jsdelivr.net/gh/" + Repo + "@updates"
	bases := []string{Releases + "/latest/download", raw, cdn}
	preview := []string{raw + "/preview", cdn + "/preview"}
	mirror := strings.TrimRight(os.Getenv("DEZIROSLIDES_UPDATE_BASE"), "/")
	if secure(mirror) {
		bases = append([]string{mirror}, bases...)
		preview = append([]string{mirror + "/preview"}, preview...)
	} else {
		mirror = ""
	}
	client := &http.Client{Transport: netproxy.Transport(), Timeout: 5 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if !secure(req.URL.String()) || len(via) > 8 {
			return errors.New("update redirect refused")
		}
		return nil
	}}
	return &Source{target: runtime.GOOS + "-" + runtime.GOARCH, key: PublicKey(), client: client, bases: bases, preview: preview, mirror: mirror}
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

func (s *Source) readChannel(ctx context.Context, base string, preview bool) (Manifest, error) {
	m, err := s.read(ctx, base)
	if err == nil && preview != strings.Contains(m.Version, "-rc.") {
		err = errors.New("update feed: wrong channel")
	}
	return m, err
}

// Stable clients keep their existing failover order, including the optional
// local mirror. They never request preview paths or accept a misplaced RC.
func (s *Source) stable(ctx context.Context) (Manifest, error) {
	var errs []error
	for _, base := range s.bases {
		m, err := s.readChannel(ctx, base, false)
		if err == nil {
			return m, nil
		}
		errs = append(errs, err)
		if ctx.Err() != nil {
			return Manifest{}, ctx.Err()
		}
	}
	return Manifest{}, errors.Join(errs...)
}

// The preview directory and the stable release are published independently.
// Check both concurrently and compare only verified versions. A CDN may still
// serve rc.2 after rc.10 is available, or after the final release shipped.
func (s *Source) newest(ctx context.Context) (Manifest, error) {
	type result struct {
		m   Manifest
		err error
	}
	n := len(s.bases) + len(s.preview)
	results := make(chan result, n)
	check := func(base string, preview bool) {
		m, err := s.readChannel(ctx, base, preview)
		results <- result{m, err}
	}
	for _, base := range s.bases {
		go check(base, false)
	}
	for _, base := range s.preview {
		go check(base, true)
	}
	var best Manifest
	var errs []error
	seenPreview := false
	for range n {
		r := <-results
		if r.err != nil {
			errs = append(errs, r.err)
			continue
		}
		seenPreview = seenPreview || strings.Contains(r.m.Version, "-rc.")
		if best.Version == "" || semver.Compare("v"+r.m.Version, "v"+best.Version) > 0 {
			best = r.m
		}
	}
	if ctx.Err() != nil {
		return Manifest{}, ctx.Err()
	}
	if best.Version == "" {
		return Manifest{}, errors.Join(errs...)
	}
	current := "v" + strings.TrimPrefix(s.RunningVersion, "v")
	if !seenPreview && semver.IsValid(current) && semver.Compare("v"+best.Version, current) <= 0 {
		return Manifest{}, ErrPreviewUnavailable
	}
	return best, nil
}

func (s *Source) Manifest(ctx context.Context, allowPrereleases bool) (io.ReadCloser, error) {
	load := s.stable
	if allowPrereleases {
		load = s.newest
	}
	m, err := load(ctx)
	if err != nil {
		return nil, err
	}
	if m.Version == "" {
		return nil, errors.New("no update sources configured")
	}
	data, _ := json.Marshal(m)
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (s *Source) Open(ctx context.Context, addr string) (io.ReadCloser, error) {
	if s.mirror != "" {
		name := addr[strings.LastIndex(addr, "/")+1:]
		if strings.Contains(name, "-rc.") {
			if b, err := s.fetch(ctx, s.mirror+"/preview/"+name); err == nil {
				return b, nil
			}
		}
		if b, e := s.fetch(ctx, s.mirror+"/"+name); e == nil {
			return b, nil
		}
	}
	return s.fetch(ctx, addr)
}
