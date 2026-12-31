package cmd

import (
	"context"
	"fmt"

	"github.com/legnoh/smart-meter-monitor/internal/usbserial"

	"go.bug.st/serial"
)

type GlobalFlags struct {
	Debug bool `name:"debug" env:"DEBUG" help:"デバッグログを出力します。"`
}

func ListPorts() error {
	ports, err := serial.GetPortsList()
	if err != nil {
		return err
	}
	for _, port := range ports {
		fmt.Println(port)
	}
	return nil
}

type PortsCmd struct {
	USB bool `help:"RS-WSUHA-P の候補と USB シリアル番号を表示します。"`
}

func (c PortsCmd) Run() error {
	if !c.USB {
		return ListPorts()
	}
	adapters, err := usbserial.Adapters(context.Background())
	if err != nil {
		return err
	}
	for _, adapter := range adapters {
		fmt.Printf("%s\t%s\n", adapter.Path, adapter.Serial)
	}
	return nil
}
