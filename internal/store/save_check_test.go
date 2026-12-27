package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
)

func TestSavedRasterCheckIsBoundToActualBytes(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 21, 13))); err != nil {
		t.Fatal(err)
	}
	original := data.Bytes()
	valid, err := Resource("test.png", "image/png", "", original)
	if err != nil {
		t.Fatal(err)
	}
	key := rasterKey(sha256.Sum256(original))
	resource.Shared.Drop(key)
	defer resource.Shared.Drop(key)
	if _, err := DecodeRaster(original); err != nil {
		t.Fatal(err)
	}
	if !resource.Shared.Contains(key) {
		t.Fatal("missing proof of complete decode")
	}
	before := resource.Shared.Snapshot().ByKind[resource.Codec].Hits
	if err := CheckRenderedAsset(valid); err != nil {
		t.Fatal(err)
	}
	if resource.Shared.Snapshot().ByKind[resource.Codec].Hits <= before {
		t.Fatal("save repeated the previous decode")
	}
	mistyped := Copy(valid)
	mistyped["mediaType"] = "image/jpeg"
	if CheckRenderedAsset(mistyped) == nil {
		t.Fatal("cache bypassed declared type check")
	}
	// Keep a readable PNG header but remove the tail after the header.
	short := original[:len(original)-14]
	if _, _, err := image.DecodeConfig(bytes.NewReader(short)); err != nil {
		t.Fatal(err)
	}
	stale := Copy(valid)
	stale["data"] = base64.StdEncoding.EncodeToString(short)
	if ValidateMedia(O{"assets": []any{valid, stale}}) == nil {
		t.Fatal("a duplicate digest hid different data")
	}
	stale["digest"] = dzs.Sum(short)
	for range 2 {
		if CheckRenderedAsset(stale) == nil {
			t.Fatal("truncated image accepted on verification")
		}
	}
	if resource.Shared.Contains(rasterKey(sha256.Sum256(short))) {
		t.Fatal("failed decode was cached")
	}
}

func TestCompiledSnapshotStillChecksDestination(t *testing.T) {
	db, err := New(NewPresentation(), "")
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "test.dzs")
	if err = db.Save(out); err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a broken producer passing a stale plan. Read-back still has
	// to reject an invalid reference before the original can be replaced.
	snap := db.Read()
	next := *snap.Plan
	next.Doc = Copy(next.Doc)
	Obj(List(next.Doc["slides"])[0])["sceneId"] = "missing"
	snap.Plan = &next
	if err = db.SaveSnapshot(t.Context(), out, snap, SaveOptions{}); err == nil {
		t.Fatal("committed an invalid read-back")
	}
	got, err := os.ReadFile(out)
	if err != nil || !bytes.Equal(want, got) {
		t.Fatal("failed save replaced its destination", err)
	}
}
