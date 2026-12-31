package monitor

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const natureRemoAPI = "https://api.nature.global/1"

type natureRemoConfig struct {
	Token       string `toml:"token"`
	ApplianceID string `toml:"appliance_id"`
}

func sendAirconOff(ctx context.Context, client *http.Client, baseURL string, cfg natureRemoConfig) error {
	endpoint := baseURL + "/appliances/" + url.PathEscape(cfg.ApplianceID) + "/aircon_settings"
	body := url.Values{"button": {"power-off"}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(body))
	if err != nil {
		return errors.New("Nature Remo のリクエストを作成できませんでした")
	}
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("Nature Remo への送信に失敗しました（通信エラー）")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Nature Remo への送信に失敗しました（HTTP %d）", resp.StatusCode)
	}
	return nil
}
