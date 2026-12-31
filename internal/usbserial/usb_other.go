//go:build !darwin && !linux

package usbserial

import (
	"context"
	"errors"
)

func list(context.Context) ([]port, error) {
	return nil, errors.New("この OS では USB ポートの自動検出を利用できません。port を指定してください")
}
