package monitor

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

type config struct {
	USBSerial     string            `toml:"usb_serial"`
	Port          string            `toml:"port"`
	RouteID       string            `toml:"route_id"`
	RoutePassword string            `toml:"route_password"`
	Webhook       string            `toml:"discord_webhook"`
	Threshold     float64           `toml:"threshold_amps"`
	Voltage       float64           `toml:"voltage"`
	RTSCTS        bool              `toml:"rtscts"`
	HexPayload    bool              `toml:"hex_payload"`
	NatureRemo    *natureRemoConfig `toml:"nature_remo"`
}

var (
	passwordPattern = regexp.MustCompile(`^[!-~]{12}$`)
	remoID          = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
	remoToken       = regexp.MustCompile(`^[!-~]+$`)
	webhookPath     = regexp.MustCompile(`^/api/webhooks/[0-9]+/[A-Za-z0-9_-]+$`)
)

func loadConfig(path string) (config, error) {
	var cfg config
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("設定ファイル %q を開けません: %w", path, err)
	}
	if err := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields().Decode(&cfg); err != nil {
		return cfg, errors.New("設定ファイルを読み込めません。config.example.toml と照合してください")
	}
	switch {
	case strings.TrimSpace(cfg.Port) == "":
		return cfg, errors.New("port にシリアルポートを指定してください")
	case !validHex(cfg.RouteID, 32):
		return cfg, errors.New("route_id に Bルート認証 ID を指定してください")
	case !passwordPattern.MatchString(cfg.RoutePassword):
		return cfg, errors.New("route_password に Bルート認証パスワードを指定してください")
	case !positive(cfg.Threshold) || !positive(cfg.Voltage):
		return cfg, errors.New("threshold_amps と voltage に正の有限値を指定してください")
	case cfg.RTSCTS:
		return cfg, errors.New("Go 版ではモジュールの RTS/CTS を無効にし、rtscts = false にしてください")
	}
	if cfg.NatureRemo != nil {
		if cfg.NatureRemo.ApplianceID != "" && len(cfg.NatureRemo.Targets) != 0 {
			return cfg, errors.New("nature_remo.appliance_id と nature_remo.targets はどちらか一方を指定してください")
		}
		targets := cfg.NatureRemo.targets()
		if len(targets) == 0 {
			return cfg, errors.New("Nature Remo の操作対象を1台以上指定してください")
		}
		seen := make(map[string]bool)
		for _, target := range targets {
			if (target.ApplianceID == "") == (target.SignalID == "") {
				return cfg, errors.New("各 nature_remo.targets には appliance_id または signal_id を1つ指定してください")
			}
			id := target.ApplianceID + target.SignalID
			if !remoID.MatchString(id) || strings.TrimSpace(target.Name) == "" || len([]rune(target.Name)) > 100 {
				return cfg, errors.New("Nature Remo の対象名（100文字以内）と正しい家電 ID または信号 ID を指定してください")
			}
			key := strings.ToLower(id)
			if seen[key] {
				return cfg, errors.New("Nature Remo の操作対象 ID が重複しています")
			}
			seen[key] = true
		}
		if !remoToken.MatchString(cfg.NatureRemo.Token) {
			return cfg, errors.New("nature_remo.token に Nature Remo のアクセストークンを指定してください")
		}
	}
	u, err := url.Parse(cfg.Webhook)
	if err != nil || u.Scheme != "https" || (u.Host != "discord.com" && u.Host != "discordapp.com") ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || !webhookPath.MatchString(u.EscapedPath()) {
		return cfg, errors.New("discord_webhook に Discord の Webhook URL を指定してください")
	}
	return cfg, nil
}

func positive(n float64) bool {
	return n > 0 && !math.IsInf(n, 0)
}

//go:embed config.example.toml
var exampleConfig []byte

func DefaultConfigPath() (string, error) {
	// A Homebrew executable resolves to PREFIX/Cellar/smart-meter-monitor/VERSION/bin.
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			bin := filepath.Dir(resolved)
			formula := filepath.Dir(filepath.Dir(bin))
			cellars := filepath.Dir(formula)
			if filepath.Base(bin) == "bin" && filepath.Base(formula) == "smart-meter-monitor" && filepath.Base(cellars) == "Cellar" {
				return filepath.Join(filepath.Dir(cellars), "etc", "smart-meter-monitor", "config.toml"), nil
			}
		}
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("設定ディレクトリを特定できません。--config で指定してください: %w", err)
	}
	return filepath.Join(dir, "smart-meter-monitor", "config.toml"), nil
}

func InitConfig(path string) (bool, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return false, err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		info, statErr := os.Stat(path)
		if statErr == nil && info.Mode().IsRegular() {
			return false, nil
		}
		return false, err
	}
	if err != nil {
		return false, err
	}
	_, writeErr := file.Write(exampleConfig)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return false, errors.Join(err, os.Remove(path))
	}
	return true, nil
}
