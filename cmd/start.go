package cmd

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/legnoh/smart-meter-monitor/internal/monitor"
)

type StartCmd struct {
	Config      string `help:"設定ファイルのパス。"`
	CheckConfig bool   `help:"設定ファイルを検証して終了します。"`
	LogFile     string `help:"自動ローテーションするログファイルのパス。"`
	ListPorts   bool   `hidden:""`
}

func (c StartCmd) Run() error {
	if c.ListPorts {
		return ListPorts()
	}
	path := c.Config
	if path == "" {
		var err error
		path, err = monitor.DefaultConfigPath()
		if err != nil {
			return err
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return monitor.Run(ctx, path, c.LogFile, c.CheckConfig)
}

// LegacyStartCmd preserves pre-subcommand CLI invocations and their default path.
type LegacyStartCmd struct {
	StartCmd `embed:""`
}

func (c LegacyStartCmd) Run() error {
	if c.Config == "" {
		c.Config = "config.toml"
	}
	return c.StartCmd.Run()
}
