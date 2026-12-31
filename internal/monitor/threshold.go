package monitor

import (
	"context"
	"fmt"
	"net/http"

	"github.com/legnoh/smart-meter-monitor/internal/logger"
)

type thresholdState struct {
	alertSent bool
	offSent   map[remoTarget]bool
	noticeDue map[remoTarget]int
}

func (s *thresholdState) check(ctx context.Context, client *http.Client, remoURL string, cfg config, watts int32, amps float64) {
	log := logger.Default
	if amps <= cfg.Threshold {
		s.alertSent = false
		clear(s.offSent)
	} else {
		if cfg.NatureRemo != nil {
			for _, target := range cfg.NatureRemo.targets() {
				if s.offSent[target] {
					continue
				}
				if err := sendRemoOff(ctx, client, remoURL, cfg.NatureRemo.Token, target); err != nil {
					log.Warn("電源オフ指示に失敗しました", "target", target.Name, "error", err)
					continue
				}
				if s.offSent == nil {
					s.offSent = make(map[remoTarget]bool)
					s.noticeDue = make(map[remoTarget]int)
				}
				s.offSent[target] = true
				s.noticeDue[target]++
				log.Info("Nature Remo が電源オフ指示を受け付けました", "target", target.Name)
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
	if cfg.NatureRemo != nil {
		for _, target := range cfg.NatureRemo.targets() {
			if s.noticeDue[target] == 0 {
				continue
			}
			content := fmt.Sprintf("❄️ しきい値超過を受け、Nature Remo が「%s」への電源オフ指示を受け付けました。", target.Name)
			if n := s.noticeDue[target]; n > 1 {
				content += fmt.Sprintf("（未通知分 %d 件）", n)
			}
			if err := notify(ctx, client, cfg.Webhook, content); err != nil {
				log.Warn("Discord の電源オフ通知に失敗しました", "target", target.Name, "error", err)
			} else {
				delete(s.noticeDue, target)
				log.Info("Discord に電源オフ指示を通知しました", "target", target.Name)
			}
		}
	}
}
