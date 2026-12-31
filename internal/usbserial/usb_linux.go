package usbserial

import (
	"context"
	"fmt"
	"strconv"

	"go.bug.st/serial/enumerator"
)

func list(ctx context.Context) ([]port, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	details, err := enumerator.GetDetailedPortsList()
	if err != nil {
		return nil, fmt.Errorf("Linux の USB シリアルポートを取得できません: %w", err)
	}
	var ports []port
	for _, d := range details {
		if d.IsUSB {
			vid, _ := strconv.ParseUint(d.VID, 16, 16)
			pid, _ := strconv.ParseUint(d.PID, 16, 16)
			ports = append(ports, port{path: d.Name, serial: d.SerialNumber, vid: vid, pid: pid})
		}
	}
	return ports, nil
}
