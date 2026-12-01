package logutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriterCreatesItsFolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "logs", "momail.log")
	w, err := NewRotatableWriter(path, 1)
	if err != nil {
		t.Fatalf("a log in a folder that does not exist yet: %v", err)
	}
	t.Cleanup(func() { w.Close() })
	if _, err := w.Write([]byte("hello\n")); err != nil {
		t.Fatal(err)
	}
	// Past the size limit it rotates, and keeps writing.
	big := make([]byte, 2048)
	w.Write(big)
	if _, err := w.Write([]byte("after\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".old"); err != nil {
		t.Errorf("not rotated: %v", err)
	}
	if data, _ := os.ReadFile(path); string(data) != "after\n" {
		t.Errorf("after rotating: %q", data)
	}
}
