package main

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/pelletier/go-toml/v2"
	"go.bug.st/serial"
)

const interval = 10 * time.Second

type config struct {
	Port          string  `toml:"port"`
	RouteID       string  `toml:"route_id"`
	RoutePassword string  `toml:"route_password"`
	Webhook       string  `toml:"discord_webhook"`
	Threshold     float64 `toml:"threshold_amps"`
	Voltage       float64 `toml:"voltage"`
	RTSCTS        bool    `toml:"rtscts"`
	HexPayload    bool    `toml:"hex_payload"`
}

var (
	passwordPattern = regexp.MustCompile(`^[!-~]{12}$`)
	webhookPath     = regexp.MustCompile(`^/api/webhooks/[0-9]+/[A-Za-z0-9_-]+$`)
	discord         = &http.Client{
		Timeout: 3 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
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
	port, err := serial.Open(cfg.Port, &serial.Mode{BaudRate: 115200})
	if err != nil {
		return fmt.Errorf("シリアルポート %q を開けません: %w", cfg.Port, err)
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
	log.Print("スマートメーターを検索しています")
	if err := m.connect(cfg); err != nil {
		return err
	}
	log.Print("Bルートに接続しました")
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		watts, err := m.watts()
		if err != nil {
			return err
		}
		amps := float64(max(0, watts)) / cfg.Voltage
		log.Printf("瞬時電力 %+d W / 電流換算 %.2f A", watts, amps)
		if amps <= cfg.Threshold {
			*notified = false
		} else if !*notified {
			if err := notify(ctx, discord, cfg, watts, amps); err != nil {
				log.Print(err)
			} else {
				*notified = true
				log.Print("Discord に通知しました")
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

//go:embed config.example.toml
var exampleConfig []byte

func defaultConfigPath() (string, error) {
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

func initConfig(path string) (bool, error) {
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

func main() {
	args := os.Args[1:]
	command := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command, args = args[0], args[1:]
	}
	if command != "" && command != "init" && command != "start" {
		log.Fatalf("不明なコマンド %q。init または start を指定してください", command)
	}
	options := flag.NewFlagSet("smart-meter-monitor "+command, flag.ExitOnError)
	options.Usage = func() {
		fmt.Fprintln(options.Output(), "使用法: smart-meter-monitor init [--config PATH]")
		fmt.Fprintln(options.Output(), "        smart-meter-monitor start [--config PATH] [--check-config]")
		fmt.Fprintln(options.Output(), "        smart-meter-monitor --list-ports")
		options.PrintDefaults()
	}
	path := options.String("config", "", "設定ファイルのパス")
	var list, check bool
	if command != "init" {
		options.BoolVar(&list, "list-ports", false, "シリアルポートを表示して終了")
		options.BoolVar(&check, "check-config", false, "設定ファイルを検証して終了")
	}
	options.Parse(args)
	if options.NArg() != 0 {
		log.Fatal("余分な引数があります。--help で使用法を確認してください")
	}
	if list {
		ports, err := serial.GetPortsList()
		if err != nil {
			log.Fatal(err)
		}
		for _, port := range ports {
			fmt.Println(port)
		}
		return
	}
	if *path == "" {
		if command == "" {
			// Preserve the previous default for scripts without a subcommand.
			*path = "config.toml"
		} else {
			var err error
			*path, err = defaultConfigPath()
			if err != nil {
				log.Fatal(err)
			}
		}
	}
	if command == "init" {
		created, err := initConfig(*path)
		if err != nil {
			log.Fatalf("設定ファイルを初期化できません: %v", err)
		}
		if created {
			fmt.Printf("設定ファイルを作成しました: %s\n", *path)
		} else {
			fmt.Printf("既存の設定ファイルがあります: %s\n", *path)
		}
		return
	}
	cfg, err := loadConfig(*path)
	if errors.Is(err, os.ErrNotExist) {
		log.Fatalf("%v。先に init を実行してください", err)
	}
	if err != nil {
		log.Fatal(err)
	}
	if check {
		fmt.Println("設定ファイルの形式は正常です")
		return
	}
	monitor(cfg)
}

func monitor(cfg config) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	notified := false
	for ctx.Err() == nil {
		err := session(ctx, cfg, &notified)
		if ctx.Err() != nil {
			break
		}
		log.Printf("%v。10秒後に再接続します", err)
		wait(ctx, interval)
	}
	log.Print("監視を終了しました")
}
