package monitor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

var (
	discord = &http.Client{
		Timeout: 3 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
)

func notify(ctx context.Context, client *http.Client, cfg config, watts int32, amps float64) error {
	content := fmt.Sprintf("⚡ 使用電流の目安がしきい値を超えました\n約 %.1f A（瞬時電力 %d W、しきい値 %g A）", amps, watts, cfg.Threshold)
	body, err := json.Marshal(struct {
		Content         string `json:"content"`
		AllowedMentions struct {
			Parse [0]string `json:"parse"`
		} `json:"allowed_mentions"`
	}{Content: content})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.Webhook+"?wait=true", bytes.NewReader(body))
	if err != nil {
		return errors.New("Discord のリクエストを作成できませんでした")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "SmartMeterMonitor/1.0")
	resp, err := client.Do(req)
	if err != nil {
		// The HTTP error includes the webhook URL, which contains its token.
		return errors.New("Discord 通知に失敗しました（通信エラー）")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Discord 通知に失敗しました（HTTP %d）", resp.StatusCode)
	}
	return nil
}
