package monitor

import (
	"context"
	"fmt"
	"net/http"

	"github.com/legnoh/smart-meter-monitor/internal/logger"
)

type thresholdState struct {
	alertSent       bool
	airconOffSent   bool
	airconNoticeDue bool
}

func (s *thresholdState) check(ctx context.Context, client *http.Client, remoURL string, cfg config, watts int32, amps float64) {
	log := logger.Default
	if amps <= cfg.Threshold {
		s.alertSent = false
		s.airconOffSent = false
	} else {
		if cfg.NatureRemo != nil && !s.airconOffSent {
			if err := sendAirconOff(ctx, client, remoURL, *cfg.NatureRemo); err != nil {
				log.Warn("エアコンへの電源オフ指示に失敗しました", "error", err)
			} else {
				s.airconOffSent = true
				s.airconNoticeDue = true
				log.Info("Nature Remo がエアコンへの電源オフ指示を受け付けました")
			}
		}
		if !s.alertSent {
			content := fmt.Sprintf("⚡ 使用電流の目安がしきい値を超えました\n約 %.1f A（瞬時電力 %d W、しきい値 %g A）", amps, watts, cfg.Threshold)
			if err := notify(ctx, client, cfg.Webhook, content); err != nil {
				log.Warn("Discord のしきい値通知に失敗しました", "error", err)
			} else {
				s.alertSent = true
				log.Info("Discord にしきい値超過を通知しました")
			}
		}
	}
	if s.airconNoticeDue {
		const content = "❄️ しきい値超過を受け、Nature Remo がエアコンへの電源オフ指示を受け付けました。"
		if err := notify(ctx, client, cfg.Webhook, content); err != nil {
			log.Warn("Discord の電源オフ通知に失敗しました", "error", err)
		} else {
			s.airconNoticeDue = false
			log.Info("Discord にエアコンへの電源オフ指示を通知しました")
		}
	}
}
