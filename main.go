package main

import (
	"log/slog"

	"github.com/alecthomas/kong"
	"github.com/legnoh/smart-meter-monitor/cmd"
	"github.com/legnoh/smart-meter-monitor/internal/logger"
)

var version = "dev"

var cli struct {
	cmd.GlobalFlags `embed:""`
	Version         kong.VersionFlag `name:"version" help:"バージョンを表示します。"`

	Init   cmd.InitCmd        `cmd:"" help:"設定ディレクトリと初期設定ファイルを作成します。"`
	Start  cmd.StartCmd       `cmd:"" help:"スマートメーターの監視を開始します。"`
	Ports  cmd.PortsCmd       `cmd:"" help:"シリアルポートの一覧を表示します。"`
	Legacy cmd.LegacyStartCmd `cmd:"" hidden:"" default:"withargs"`
}

func main() {
	ctx := kong.Parse(
		&cli,
		kong.Name("smart-meter-monitor"),
		kong.Description("Wi-SUN Bルートでスマートメーターを監視し、Discord に通知します。"),
		kong.UsageOnError(),
		kong.Vars{"version": version},
	)

	level := slog.LevelInfo
	if cli.Debug {
		level = slog.LevelDebug
	}
	log := logger.NewWithLevel(level)
	logger.Default = log
	log.Debug("CLI を開始しました", "command", ctx.Command())
	if err := ctx.Run(); err != nil {
		log.Error("コマンドに失敗しました", "error", err)
		ctx.Exit(1)
	}
}
