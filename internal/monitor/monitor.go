package monitor

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/legnoh/smart-meter-monitor/internal/logger"
	"github.com/legnoh/smart-meter-monitor/internal/usbserial"
	"go.bug.st/serial"
)

const interval = 10 * time.Second

func wait(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func session(ctx context.Context, cfg config, notified *bool) error {
	log := logger.Default
	path := cfg.Port
	auto := path == "auto"
	if auto {
		adapter, err := usbserial.Find(ctx, cfg.USBSerial)
		if err != nil {
			return err
		}
		path = adapter.Path
	}
	port, err := serial.Open(path, &serial.Mode{BaudRate: 115200})
	if err != nil {
		return fmt.Errorf("シリアルポート %q を開けません: %w", path, err)
	}
	defer port.Close()
	if err := port.SetReadTimeout(200 * time.Millisecond); err != nil {
		return err
	}
	if !wait(ctx, 3*time.Second) {
		return ctx.Err()
	}
	if err := port.ResetInputBuffer(); err != nil {
		return err
	}
	m := &meter{ctx: ctx, port: port, hexPayload: cfg.HexPayload}
	m.source = &serialReader{meter: m}
	m.reader = bufio.NewReader(m.source)
	if auto {
		if err := m.identify(); err != nil {
			return fmt.Errorf("ポート %q の Wi-SUN モジュールを確認できません: %w", path, err)
		}
		log.Info("Wi-SUN USB アダプターを検出しました", "port", path)
	}
	log.Info("スマートメーターを検索しています")
	if err := m.connect(cfg); err != nil {
		return err
	}
	log.Info("Bルートに接続しました")
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		watts, err := m.watts()
		if err != nil {
			return err
		}
		amps := float64(max(0, watts)) / cfg.Voltage
		log.Info("瞬時電力を計測しました", "watts", watts, "amps", amps)
		if amps <= cfg.Threshold {
			*notified = false
		} else if !*notified {
			if err := notify(ctx, discord, cfg, watts, amps); err != nil {
				log.Warn("Discord 通知に失敗しました", "error", err)
			} else {
				*notified = true
				log.Info("Discord に通知しました")
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
	return ctx.Err()
}

func Run(ctx context.Context, path string, check bool) error {
	cfg, err := loadConfig(path)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w。先に init を実行してください", err)
	}
	if err != nil {
		return err
	}
	if check {
		fmt.Println("設定ファイルの形式は正常です")
		return nil
	}
	log := logger.Default
	notified := false
	for ctx.Err() == nil {
		err := session(ctx, cfg, &notified)
		if ctx.Err() != nil {
			break
		}
		log.Warn("10秒後に再接続します", "error", err)
		wait(ctx, interval)
	}
	log.Info("監視を終了しました")
	return nil
}
