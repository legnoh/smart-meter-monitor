package monitor

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiscordNotification(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || r.Method != http.MethodPost || r.URL.RawQuery != "wait=true" ||
			r.Header.Get("Content-Type") != "application/json" ||
			!strings.Contains(string(body), "26.0 A") ||
			!strings.Contains(string(body), `"allowed_mentions":{"parse":[]}`) {
			t.Errorf("unexpected webhook request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := config{Webhook: server.URL, Threshold: 25}
	if err := notify(context.Background(), server.Client(), cfg, 2600, 26); err != nil {
		t.Fatal(err)
	}
}

func TestInitConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "smart-meter-monitor", "config.toml")
	created, err := InitConfig(path)
	if !created || err != nil {
		t.Fatalf("initConfig = %t, %v", created, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0600 {
		t.Fatalf("file permissions = %04o, want 0600", got)
	}
	if _, err := loadConfig(path); err != nil {
		t.Fatalf("generated TOML: %v", err)
	}
	const existing = "# user settings\n"
	if err := os.WriteFile(path, []byte(existing), 0600); err != nil {
		t.Fatal(err)
	}
	created, err = InitConfig(path)
	if created || err != nil {
		t.Fatalf("repeat initConfig = %t, %v", created, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != existing {
		t.Fatalf("existing config was changed, read error = %v", err)
	}
}
