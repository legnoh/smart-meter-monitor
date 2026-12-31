package monitor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestThresholdAirconOffAndNotifications(t *testing.T) {
	const appliance = "a9a70f3d-5df0-46b2-9e25-bd4065c5a75f"
	var actions, alerts, offNotices int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/appliances/" + appliance + "/aircon_settings":
			actions++
			if err := r.ParseForm(); err != nil || r.Method != http.MethodPost ||
				r.Header.Get("Authorization") != "Bearer test-token" || r.PostForm.Get("button") != "power-off" {
				t.Error("invalid Nature Remo power-off request")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if actions == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
			}
		case "/webhook":
			var body struct {
				Content string
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("invalid Discord payload: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			switch {
			case strings.Contains(body.Content, "電源オフ"):
				offNotices++
				if offNotices == 1 {
					w.WriteHeader(http.StatusServiceUnavailable)
				}
			case strings.Contains(body.Content, "しきい値を超えました"):
				alerts++
			default:
				t.Errorf("unexpected Discord content: %q", body.Content)
			}
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	cfg := config{Threshold: 25, Webhook: server.URL + "/webhook"}
	var state thresholdState
	check := func(amps float64, wantActions, wantAlerts, wantOffNotices int) {
		t.Helper()
		state.check(context.Background(), server.Client(), server.URL, cfg, 2600, amps)
		if actions != wantActions || alerts != wantAlerts || offNotices != wantOffNotices {
			t.Fatalf("requests (power-off, threshold alert, off notice) = (%d, %d, %d), want (%d, %d, %d)",
				actions, alerts, offNotices, wantActions, wantAlerts, wantOffNotices)
		}
	}

	check(26, 0, 1, 0) // Existing configurations only alert.
	cfg.NatureRemo = &natureRemoConfig{ApplianceID: appliance, Token: "test-token"}
	check(25, 0, 1, 0) // At the threshold there is no action.
	check(26, 1, 2, 0) // API failure has no success notice.
	check(27, 2, 2, 1) // Retry the failed off command. The success notice fails once.
	check(24, 2, 2, 2) // Retry the notice even though consumption has dropped.
	check(26, 3, 3, 3) // Re-arm after a below-threshold measurement.
	check(27, 3, 3, 3) // No repeated requests during the same event.
}

func TestMultipleRemoTargetsRetryIndependently(t *testing.T) {
	requests := make(map[string]int)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests[r.URL.Path]++
		if r.URL.Path == "/signals/off/send" && requests[r.URL.Path] == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer server.Close()

	cfg := config{Threshold: 25, Webhook: server.URL + "/webhook", NatureRemo: &natureRemoConfig{
		Token: "test-token",
		Targets: []remoTarget{
			{Name: "リビング", ApplianceID: "ac1"},
			{Name: "寝室", ApplianceID: "ac2"},
			{Name: "照明", SignalID: "off"},
		},
	}}
	var state thresholdState
	for range 3 {
		state.check(context.Background(), server.Client(), server.URL, cfg, 2600, 26)
	}
	for path, want := range map[string]int{
		"/appliances/ac1/aircon_settings": 1,
		"/appliances/ac2/aircon_settings": 1,
		"/signals/off/send":               2,
		"/webhook":                        4,
	} {
		if got := requests[path]; got != want {
			t.Errorf("%s got %d requests, want %d", path, got, want)
		}
	}
}
