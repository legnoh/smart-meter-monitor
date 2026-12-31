package cmd

import (
	"fmt"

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

type PortsCmd struct{}

func (PortsCmd) Run() error {
	return ListPorts()
}
