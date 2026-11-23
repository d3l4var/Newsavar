package storage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveRemoteIsContentAddressedAndIdempotent(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("image-bytes"))
	}))
	defer ts.Close()
	dir := t.TempDir()
	s := Store{Root: dir, HTTPClient: ts.Client(), MaxBytes: 1024, AllowPrivateHosts: true}
	p1, n1, hash1, err := s.SaveRemote(context.Background(), ts.URL+"/x.jpg", "image/jpeg", "")
	if err != nil {
		t.Fatal(err)
	}
	p2, n2, hash2, err := s.SaveRemote(context.Background(), ts.URL+"/x.jpg", "image/jpeg", hash1)
	if err != nil {
		t.Fatal(err)
	}
	if p1 != p2 || n1 != n2 || hash1 != hash2 {
		t.Fatalf("not idempotent: %q %q %d %d %s %s", p1, p2, n1, n2, hash1, hash2)
	}
	data, err := os.ReadFile(p1)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "image-bytes" {
		t.Fatalf("unexpected data")
	}
	if filepath.Dir(filepath.Dir(p1)) == dir {
		t.Fatalf("expected content addressed subdirectories")
	}
}
