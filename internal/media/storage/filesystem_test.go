package storage

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveRemoteIsContentAddressedAndIdempotent(t *testing.T) {
	// A real image: SaveRemote decodes what it downloads, so placeholder bytes
	// are no longer accepted.
	png := encodePNG(t, 64, 48)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(png)
	}))
	defer ts.Close()
	dir := t.TempDir()
	s := Store{Root: dir, HTTPClient: ts.Client(), MaxBytes: 1 << 20, AllowPrivateHosts: true}
	first, err := s.SaveRemote(context.Background(), ts.URL+"/x.png", "image/png", "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.SaveRemote(context.Background(), ts.URL+"/x.png", "image/png", first.Digest)
	if err != nil {
		t.Fatal(err)
	}
	if first.Path != second.Path || first.Size != second.Size || first.Digest != second.Digest {
		t.Fatalf("not idempotent: %+v vs %+v", first, second)
	}
	data, err := os.ReadFile(first.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, png) {
		t.Fatal("stored bytes differ from the served image")
	}
	if filepath.Dir(filepath.Dir(first.Path)) == dir {
		t.Fatalf("expected content addressed subdirectories")
	}
}
