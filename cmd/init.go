package cmd

import (
	"fmt"

	"github.com/legnoh/smart-meter-monitor/internal/monitor"
)

type InitCmd struct {
	Config string `help:"設定ファイルのパス。"`
}

func (c InitCmd) Run() error {
	path := c.Config
	if path == "" {
		var err error
		path, err = monitor.DefaultConfigPath()
		if err != nil {
			return err
		}
	}
	created, err := monitor.InitConfig(path)
	if err != nil {
		return fmt.Errorf("設定ファイルを初期化できません: %w", err)
	}
	if created {
		fmt.Printf("設定ファイルを作成しました: %s\n", path)
	} else {
		fmt.Printf("既存の設定ファイルがあります: %s\n", path)
	}
	return nil
}
