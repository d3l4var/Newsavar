package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/d3l4var/Newsavar/internal/media/domain"
)

// encodePNG builds a PNG of the requested size; a uniform fill keeps it cheap
// even at 15000x100.
func encodePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetGray(x, y, color.Gray{Y: uint8((x + y) % 256)})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func serve(t *testing.T, data []byte, mime string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", mime)
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestSaveRemoteNormalizesOversizedImage is the regression guard for the dead
// letters: a 15000x100 strip violates Telegram's ratio limit, so it must be
// cropped/scaled and stored — with the dimensions and digest of the file that
// actually landed on disk.
func TestSaveRemoteNormalizesOversizedImage(t *testing.T) {
	original := encodePNG(t, 15000, 100)
	srv := serve(t, original, "image/png")
	sum := sha256.Sum256(original)
	hint := hex.EncodeToString(sum[:])

	dir := t.TempDir()
	s := Store{Root: dir, HTTPClient: srv.Client(), MaxBytes: 20 << 20, AllowPrivateHosts: true}
	saved, err := s.SaveRemote(context.Background(), srv.URL, "image/png", hint)
	if err != nil {
		t.Fatalf("SaveRemote: %v", err)
	}
	if err := domain.CheckTelegramPhotoDimensions(saved.Width, saved.Height); err != nil {
		t.Fatalf("stored image still violates Telegram limits (%dx%d): %v", saved.Width, saved.Height, err)
	}
	if saved.Width > maxNormalizedSide || saved.Height > maxNormalizedSide {
		t.Fatalf("long side not capped: %dx%d", saved.Width, saved.Height)
	}
	if saved.MIMEType != "image/jpeg" {
		t.Fatalf("MIME = %q, want image/jpeg after re-encode", saved.MIMEType)
	}

	// The digest and dimensions must describe the bytes on disk, not the source.
	onDisk, err := os.ReadFile(saved.Path)
	if err != nil {
		t.Fatalf("read stored file: %v", err)
	}
	if int64(len(onDisk)) != saved.Size {
		t.Fatalf("size = %d, file has %d bytes", saved.Size, len(onDisk))
	}
	diskSum := sha256.Sum256(onDisk)
	if hex.EncodeToString(diskSum[:]) != saved.Digest {
		t.Fatal("digest does not match the stored bytes")
	}
	img, err := jpeg.Decode(bytes.NewReader(onDisk))
	if err != nil {
		t.Fatalf("decode stored jpeg: %v", err)
	}
	if b := img.Bounds(); b.Dx() != saved.Width || b.Dy() != saved.Height {
		t.Fatalf("stored image is %dx%d, metadata says %dx%d", b.Dx(), b.Dy(), saved.Width, saved.Height)
	}
}

// TestSaveRemoteLeavesConformingImageUntouched: a normal photo must not be
// re-encoded (no quality loss, no needless CPU).
func TestSaveRemoteLeavesConformingImageUntouched(t *testing.T) {
	original := encodePNG(t, 1200, 800)
	srv := serve(t, original, "image/png")
	dir := t.TempDir()
	s := Store{Root: dir, HTTPClient: srv.Client(), MaxBytes: 10 << 20, AllowPrivateHosts: true}

	saved, err := s.SaveRemote(context.Background(), srv.URL, "image/png", "")
	if err != nil {
		t.Fatalf("SaveRemote: %v", err)
	}
	if saved.Width != 1200 || saved.Height != 800 {
		t.Fatalf("dimensions = %dx%d, want 1200x800", saved.Width, saved.Height)
	}
	if saved.MIMEType != "image/png" {
		t.Fatalf("MIME = %q, want image/png (no re-encode)", saved.MIMEType)
	}
	onDisk, err := os.ReadFile(saved.Path)
	if err != nil {
		t.Fatalf("read stored file: %v", err)
	}
	if !bytes.Equal(onDisk, original) {
		t.Fatal("conforming image must be stored byte-for-byte")
	}
}

// TestSaveRemoteRejectsChangedChecksum keeps the integrity guarantee: the hint is
// checked against the downloaded bytes, before any re-encoding.
func TestSaveRemoteRejectsChangedChecksum(t *testing.T) {
	original := encodePNG(t, 15000, 100)
	srv := serve(t, original, "image/png")
	dir := t.TempDir()
	s := Store{Root: dir, HTTPClient: srv.Client(), MaxBytes: 20 << 20, AllowPrivateHosts: true}
	if _, err := s.SaveRemote(context.Background(), srv.URL, "image/png", "deadbeef"); err == nil {
		t.Fatal("expected a checksum mismatch error")
	}
}
