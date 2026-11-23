package validator

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/news-platform/internal/media/domain"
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
