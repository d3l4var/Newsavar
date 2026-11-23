package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSendPhotoWithPathUsesMultipart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "source.jpg")
	if err := os.WriteFile(path, []byte("validated-image-bytes"), 0640); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "multipart/form-data;") {
			t.Fatalf("content-type=%q", ct)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatal(err)
		}
		file, _, err := r.FormFile("photo")
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		data := make([]byte, 64)
		n, _ := file.Read(data)
		if string(data[:n]) != "validated-image-bytes" {
			t.Fatalf("unexpected file bytes %q", string(data[:n]))
		}
		if r.FormValue("chat_id") != "@news" || r.FormValue("caption") != "caption" {
			t.Fatal("bad form fields")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":123}}`))
	}))
	defer ts.Close()
	c := New("TOKEN")
	c.BaseURL = ts.URL
	c.HTTP = ts.Client()
	id, err := c.SendPhotoWithPath(context.Background(), "@news", "https://source.test/x.jpg", path, "caption")
	if err != nil || id != 123 {
		t.Fatalf("id=%d err=%v", id, err)
	}
}

func TestSendPhotoWithPathFallsBackToURLWithoutRecursing(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/botTOKEN/sendPhoto" {
			t.Fatalf("path=%s", r.URL.Path)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.FormValue("photo") != "https://cdn.example/image.jpg" {
			t.Fatalf("photo=%q", r.FormValue("photo"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":456}}`))
	}))
	defer ts.Close()

	c := New("TOKEN")
	c.BaseURL = ts.URL
	c.HTTP = ts.Client()
	id, err := c.SendPhotoWithPath(context.Background(), "@news", "https://cdn.example/image.jpg", "", "caption")
	if err != nil || id != 456 {
		t.Fatalf("id=%d err=%v", id, err)
	}
}
