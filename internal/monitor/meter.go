package monitor

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"go.bug.st/serial"
)

type meter struct {
	ctx        context.Context
	port       serial.Port
	reader     *bufio.Reader
	source     *serialReader
	hexPayload bool
	address    netip.Addr
	tid        uint16
}

type serialReader struct {
	meter    *meter
	deadline time.Time
}

func (r *serialReader) Read(p []byte) (int, error) {
	for r.meter.ctx.Err() == nil && time.Now().Before(r.deadline) {
		n, err := r.meter.port.Read(p)
		if n > 0 || err != nil {
			return n, err
		}
	}
	if err := r.meter.ctx.Err(); err != nil {
		return 0, err
	}
	return 0, errors.New("モジュールの応答がタイムアウトしました")
}

// ERXUDP may contain binary payloads with embedded spaces and newlines.
func readRecord(reader *bufio.Reader, hexPayload bool) (string, []byte, error) {
	var line []byte
	spaces := 0
	for len(line) < 4096 {
		b, err := reader.ReadByte()
		if err != nil {
			return "", nil, err
		}
		if b == '\n' {
			return strings.TrimSpace(string(line)), nil, nil
		}
		line = append(line, b)
		if b != ' ' {
			continue
		}
		spaces++
		if spaces != 9 || !bytes.HasPrefix(line, []byte("ERXUDP ")) {
			continue
		}
		fields := strings.Fields(string(line))
		if len(fields) != 9 {
			return "", nil, errors.New("ERXUDP ヘッダーが不正です")
		}
		size, err := strconv.ParseUint(fields[8], 16, 16)
		if err != nil || size > 4096 {
			return "", nil, errors.New("ERXUDP のデータ長が不正です")
		}
		if hexPayload {
			size *= 2
		}
		payload := make([]byte, size)
		if _, err := io.ReadFull(reader, payload); err != nil {
			return "", nil, err
		}
		if hexPayload {
			n, err := hex.Decode(payload, payload)
			if err != nil {
				return "", nil, errors.New("ERXUDP の16進データが不正です")
			}
			payload = payload[:n]
		}
		return string(line), payload, nil
	}
	return "", nil, errors.New("モジュールの応答が長すぎます")
}

func (m *meter) send(data []byte) error {
	if err := m.ctx.Err(); err != nil {
		return err
	}
	n, err := m.port.Write(data)
	if err != nil || n != len(data) {
		return errors.New("モジュールに送信できませんでした")
	}
	return nil
}

func (m *meter) receive(timeout time.Duration, match func(string, []byte) (bool, error)) error {
	// Keep the same buffered reader so an OK and the next event can arrive in a single read.
	source := m.source
	source.deadline = time.Now().Add(timeout)
	for time.Now().Before(source.deadline) && m.ctx.Err() == nil {
		line, payload, err := readRecord(m.reader, m.hexPayload)
		if err != nil {
			return err
		}
		done, err := match(line, payload)
		if done || err != nil {
			return err
		}
	}
	return errors.New("モジュールの応答がタイムアウトしました")
}

func (m *meter) command(command string) error {
	if err := m.send([]byte(command + "\r\n")); err != nil {
		return err
	}
	return m.receive(3*time.Second, func(line string, _ []byte) (bool, error) {
		if strings.HasPrefix(line, "FAIL") {
			name, _, _ := strings.Cut(command, " ")
			return false, fmt.Errorf("%s が拒否されました", name)
		}
		return line == "OK", nil
	})
}

type network struct {
	channel, pan, mac string
}

func validHex(s string, length int) bool {
	if len(s) != length {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func event(line string, code string) bool {
	return strings.HasPrefix(line+" ", "EVENT "+code+" ")
}

func (m *meter) scan() ([]network, error) {
	if err := m.command("SKSCAN 2 FFFFFFFF 6 0"); err != nil {
		return nil, err
	}
	var networks []network
	var fields map[string]string
	seen := make(map[network]bool)
	err := m.receive(35*time.Second, func(line string, _ []byte) (bool, error) {
		switch {
		case line == "EPANDESC" || event(line, "22"):
			candidate := network{fields["Channel"], fields["Pan ID"], fields["Addr"]}
			if validHex(candidate.channel, 2) && validHex(candidate.pan, 4) && validHex(candidate.mac, 16) && !seen[candidate] {
				seen[candidate] = true
				networks = append(networks, candidate)
			}
			fields = make(map[string]string)
		case fields != nil:
			key, value, ok := strings.Cut(line, ":")
			if ok {
				fields[key] = strings.TrimSpace(value)
			}
		}
		return event(line, "22"), nil
	})
	return networks, err
}

func (m *meter) connect(cfg config) error {
	for _, cmd := range []string{"SKRESET", "SKSETPWD C " + cfg.RoutePassword, "SKSETRBID " + cfg.RouteID} {
		if err := m.command(cmd); err != nil {
			return err
		}
	}
	networks, err := m.scan()
	if err != nil {
		return err
	}
	if len(networks) == 0 {
		return errors.New("Bルートのスキャンでスマートメーターが見つかりませんでした")
	}
	for _, net := range networks {
		for _, cmd := range []string{"SKSREG S2 " + net.channel, "SKSREG S3 " + net.pan} {
			if err := m.command(cmd); err != nil {
				return err
			}
		}
		if err := m.send([]byte("SKLL64 " + net.mac + "\r\n")); err != nil {
			return err
		}
		var address netip.Addr
		err := m.receive(3*time.Second, func(line string, _ []byte) (bool, error) {
			if strings.HasPrefix(line, "FAIL") {
				return false, errors.New("SKLL64 が拒否されました")
			}
			address, _ = netip.ParseAddr(line)
			return address.Is6() && address.Zone() == "", nil
		})
		if err != nil {
			return err
		}
		if err := m.command("SKJOIN " + strings.ToUpper(address.StringExpanded())); err != nil {
			return err
		}
		err = m.receive(20*time.Second, func(line string, _ []byte) (bool, error) {
			if event(line, "25") {
				m.address = address
				return true, nil
			}
			return event(line, "24"), nil
		})
		if err != nil || m.address.IsValid() {
			return err
		}
	}
	return errors.New("Bルート認証に失敗しました。IDとパスワードを確認してください")
}

func (m *meter) watts() (int32, error) {
	m.tid++
	frame := []byte{0x10, 0x81, 0, 0, 0x05, 0xff, 0x01, 0x02, 0x88, 0x01, 0x62, 0x01, 0xe7, 0x00}
	binary.BigEndian.PutUint16(frame[2:4], m.tid)
	header := fmt.Sprintf("SKSENDTO 1 %s 0E1A 1 0 %04X ", strings.ToUpper(m.address.StringExpanded()), len(frame))
	if err := m.send(append([]byte(header), frame...)); err != nil {
		return 0, err
	}
	var watts int32
	err := m.receive(5*time.Second, func(line string, payload []byte) (bool, error) {
		if strings.HasPrefix(line, "FAIL") || event(line, "26") || event(line, "27") || event(line, "28") {
			return false, errors.New("スマートメーターとの通信が切断されました")
		}
		if payload == nil {
			return false, nil
		}
		fields := strings.Fields(line)
		source, _ := netip.ParseAddr(fields[1])
		if source != m.address || !strings.EqualFold(fields[3], "0E1A") || !strings.EqualFold(fields[4], "0E1A") || fields[6] != "1" {
			return false, nil
		}
		value, matched, err := decodeWatts(payload, m.tid)
		watts = value
		return matched, err
	})
	return watts, err
}

func decodeWatts(payload []byte, tid uint16) (int32, bool, error) {
	header := []byte{0x10, 0x81, 0, 0, 0x02, 0x88, 0x01, 0x05, 0xff, 0x01}
	binary.BigEndian.PutUint16(header[2:4], tid)
	if !bytes.HasPrefix(payload, header) {
		return 0, false, nil
	}
	if len(payload) != 18 || !bytes.Equal(payload[10:14], []byte{0x72, 0x01, 0xe7, 0x04}) {
		return 0, true, errors.New("スマートメーターから有効な E7 応答がありません")
	}
	value := int32(binary.BigEndian.Uint32(payload[14:]))
	if value == -0x80000000 || value == 0x7ffffffe || value == 0x7fffffff {
		return 0, true, errors.New("瞬時電力が E7 の有効範囲外です")
	}
	return value, true, nil
}

// identify verifies the protocol on a detected serial port before sending any credentials.
func (m *meter) identify() error {
	if err := m.send([]byte("SKVER\r\n")); err != nil {
		return err
	}
	versionSeen := false
	return m.receive(3*time.Second, func(line string, _ []byte) (bool, error) {
		if strings.HasPrefix(line, "FAIL") {
			return false, errors.New("SKVER が拒否されました")
		}
		if line == "OK" {
			if !versionSeen {
				return false, errors.New("SKVER のバージョン応答がありません")
			}
			return true, nil
		}
		if version, ok := strings.CutPrefix(line, "EVER "); ok && version != "" {
			versionSeen = true
		}
		return false, nil
	})
}
