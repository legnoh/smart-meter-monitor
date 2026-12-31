package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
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
