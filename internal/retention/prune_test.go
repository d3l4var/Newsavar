package retention

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRemoveMediaFile mirrors the production setup: the process runs with
// MEDIA_DIR=./var/media (relative), and storage.SaveRemote returns paths
// that carry that prefix, e.g. "var/media/ab/cd/x.jpg".
func TestRemoveMediaFile(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	fp := filepath.Join(cwd, "var", "media", "ab", "cd", "x.jpg")
	if err := os.MkdirAll(filepath.Dir(fp), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fp, []byte("img"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := removeMediaFile("./var/media", "var/media/ab/cd/x.jpg"); err != nil {
		t.Fatalf("removeMediaFile: %v", err)
	}
	if _, err := os.Stat(fp); !os.IsNotExist(err) {
		t.Fatalf("expected file removed, stat err=%v", err)
	}
}

// TestRemoveMediaFileAbsoluteRoot: absolute MEDIA_DIR joined with a
// relative stored path.
func TestRemoveMediaFileAbsoluteRoot(t *testing.T) {
	root := t.TempDir()
	mediaRoot := filepath.Join(root, "var", "media")
	dir := filepath.Join(mediaRoot, "ab")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	fp := filepath.Join(dir, "y.jpg")
	if err := os.WriteFile(fp, []byte("img"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := removeMediaFile(mediaRoot, "ab/y.jpg"); err != nil {
		t.Fatalf("removeMediaFile: %v", err)
	}
	if _, err := os.Stat(fp); !os.IsNotExist(err) {
		t.Fatalf("expected file removed, stat err=%v", err)
	}
}

func TestRemoveMediaFileRefusesOutsideRoot(t *testing.T) {
	root := t.TempDir()
	err := removeMediaFile(root, "/etc/passwd")
	if err == nil {
		t.Fatal("expected error for absolute path outside media root")
	}
	err = removeMediaFile(root, "../escape-test")
	if err == nil {
		t.Fatal("expected error for parent-traversal path")
	}
	err = removeMediaFile(root, "sub/../../escape")
	if err == nil {
		t.Fatal("expected error for embedded parent traversal")
	}
}

func TestRemoveMediaFileMissingIsOK(t *testing.T) {
	root := t.TempDir()
	if err := removeMediaFile(root, root+"/nope.jpg"); err != nil {
		t.Fatalf("missing file should be treated as removed: %v", err)
	}
}
