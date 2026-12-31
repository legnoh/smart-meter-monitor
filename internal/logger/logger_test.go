package logger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRotatingLogger(t *testing.T) {
	previous := Default
	defer func() { Default = previous }()
	path := filepath.Join(t.TempDir(), "monitor.log")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(10 * 1024 * 1024); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	writer, err := OpenRotating(path)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	Default.Info("after rotation")

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "after rotation") || len(content) > 1024 {
		t.Fatal("new record was not written to a fresh log")
	}
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		backups, err := filepath.Glob(filepath.Join(filepath.Dir(path), "monitor-*.gz"))
		if err != nil {
			t.Fatal(err)
		}
		if len(backups) == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("rotated backup was not compressed")
}
