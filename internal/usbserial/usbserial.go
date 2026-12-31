package usbserial

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

const (
	adapterVID = 0x0403
	adapterPID = 0x6015
)

type port struct {
	path, serial string
	vid, pid     uint64
}

type Adapter struct {
	Path   string
	Serial string
}

// Adapters lists USB serial ports with the VID/PID used by the RS-WSUHA-P.
func Adapters(ctx context.Context) ([]Adapter, error) {
	ports, err := list(ctx)
	if err != nil {
		return nil, err
	}
	return matchingAdapters(ports), nil
}

func matchingAdapters(ports []port) []Adapter {
	var adapters []Adapter
	seen := make(map[string]bool)
	for _, p := range ports {
		if p.vid != adapterVID || p.pid != adapterPID || p.path == "" || seen[p.path] {
			continue
		}
		seen[p.path] = true
		adapters = append(adapters, Adapter{Path: p.path, Serial: p.serial})
	}
	sort.Slice(adapters, func(i, j int) bool { return adapters[i].Path < adapters[j].Path })
	return adapters
}

func Find(ctx context.Context, serial string) (Adapter, error) {
	candidates, err := Adapters(ctx)
	if err != nil {
		return Adapter{}, err
	}
	return selectAdapter(candidates, serial)
}

func selectAdapter(candidates []Adapter, serial string) (Adapter, error) {
	var matches []Adapter
	for _, candidate := range candidates {
		if serial == "" || candidate.Serial == serial {
			matches = append(matches, candidate)
		}
	}
	switch len(matches) {
	case 0:
		if serial != "" {
			return Adapter{}, fmt.Errorf("USB シリアル番号 %q の RS-WSUHA-P 候補が見つかりません", serial)
		}
		return Adapter{}, fmt.Errorf("RS-WSUHA-P の USB ポート（0403:6015）が見つかりません")
	case 1:
		return matches[0], nil
	default:
		paths := make([]string, 0, len(matches))
		for _, candidate := range matches {
			paths = append(paths, candidate.Path)
		}
		return Adapter{}, fmt.Errorf("USB ポートの候補が複数あります（%s）。ports --usb で確認し、usb_serial または port を指定してください", strings.Join(paths, ", "))
	}
}
