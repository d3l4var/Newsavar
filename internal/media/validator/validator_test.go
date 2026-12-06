package validator

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/d3l4var/Newsavar/internal/media/domain"
)

func TestValidateRemote(t *testing.T) {
	png, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(png)
	}))
	defer srv.Close()
	got, err := (Validator{AllowPrivateHosts: true}).ValidateRemote(context.Background(), domain.SourceImage{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Image.Publishable() || got.Image.SHA256 == "" {
		t.Fatalf("invalid result: %#v", got.Image)
	}
}

func TestValidateRemoteBlocksLoopbackByDefault(t *testing.T) {
	_, err := (Validator{}).ValidateRemote(context.Background(), domain.SourceImage{URL: "http://127.0.0.1/image.jpg"})
	if err == nil {
		t.Fatal("expected loopback URL to be blocked")
	}
}

// oversizedPNG returns a valid PNG whose declared dimensions violate Telegram's
// sendPhoto limits. Encoding a uniform image keeps this cheap even at 9000x2000.
func oversizedPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, w, h))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode %dx%d png: %v", w, h, err)
	}
	return buf.Bytes()
}

func TestValidateRemoteAcceptsTelegramOversizedImage(t *testing.T) {
	data := oversizedPNG(t, 9000, 2000) // sum 11000 > 10000
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	// Oversized images are accepted here; storage normalizes them and reports
	// the final dimensions. Rejecting at validation time created dead letters.
	got, err := (Validator{AllowPrivateHosts: true}).ValidateRemote(context.Background(), domain.SourceImage{URL: srv.URL})
	if err != nil {
		t.Fatalf("ValidateRemote() = %v, want the image to be accepted", err)
	}
	if got.Image.Width != 9000 || got.Image.Height != 2000 {
		t.Fatalf("dimensions = %dx%d, want the original 9000x2000", got.Image.Width, got.Image.Height)
	}
}

func TestValidateRemoteAcceptsExtremeAspectRatio(t *testing.T) {
	data := oversizedPNG(t, 4000, 100) // ratio 40 > 20
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	got, err := (Validator{AllowPrivateHosts: true}).ValidateRemote(context.Background(), domain.SourceImage{URL: srv.URL})
	if err != nil {
		t.Fatalf("ValidateRemote() = %v, want the image to be accepted", err)
	}
	if got.Image.Width != 4000 || got.Image.Height != 100 {
		t.Fatalf("dimensions = %dx%d, want the original 4000x100", got.Image.Width, got.Image.Height)
	}
}
