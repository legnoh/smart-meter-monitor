package usbserial

import (
	"context"
	"fmt"
	"os/exec"
	"time"

	"howett.net/plist"
)

type registryNode struct {
	Class    string         `plist:"IOObjectClass"`
	VID      uint64         `plist:"idVendor"`
	PID      uint64         `plist:"idProduct"`
	Serial   string         `plist:"USB Serial Number"`
	Callout  string         `plist:"IOCalloutDevice"`
	Children []registryNode `plist:"IORegistryEntryChildren"`
}

func list(ctx context.Context) ([]port, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, "/usr/sbin/ioreg", "-a", "-l", "-r", "-c", "IOUSBHostDevice").Output()
	if err != nil {
		return nil, fmt.Errorf("macOS の USB デバイス情報を取得できません: %w", err)
	}
	return parseRegistry(data)
}

func parseRegistry(data []byte) ([]port, error) {
	var nodes []registryNode
	if _, err := plist.Unmarshal(data, &nodes); err != nil {
		return nil, fmt.Errorf("macOS の USB デバイス情報を読み取れません: %w", err)
	}
	return registryPorts(nil, nodes, port{}), nil
}

func registryPorts(ports []port, nodes []registryNode, device port) []port {
	for _, node := range nodes {
		current := device
		if node.Class == "IOUSBHostDevice" {
			current = port{vid: node.VID, pid: node.PID, serial: node.Serial}
		}
		if node.Class == "IOSerialBSDClient" && node.Callout != "" {
			current.path = node.Callout
			ports = append(ports, current)
		}
		ports = registryPorts(ports, node.Children, current)
	}
	return ports
}
