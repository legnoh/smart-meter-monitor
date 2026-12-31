package monitor

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"go.bug.st/serial"
)

type transcriptPort struct {
	serial.Port
	input  *strings.Reader
	output bytes.Buffer
}

func (p *transcriptPort) Read(b []byte) (int, error)  { return p.input.Read(b) }
func (p *transcriptPort) Write(b []byte) (int, error) { return p.output.Write(b) }

func TestMeterTranscript(t *testing.T) {
	const address = "FE80:0000:0000:0000:021D:1290:1234:5678"
	const response = "ERXUDP " + address + " FE80::2 0E1A 0E1A 001D129012345678 1 0 0012 "
	const init = "OK\r\nOK\r\nOK\r\nOK\r\nEPANDESC\r\n  Channel:21\r\n  Pan ID:ABCD\r\n  Addr:001D129012345678\r\n" +
		"EVENT 22 FE80::2\r\nOK\r\nOK\r\n" + address + "\r\nOK\r\nEVENT 25 " + address + "\r\n"
	for _, hexPayload := range []bool{false, true} {
		t.Run(fmt.Sprint(hexPayload), func(t *testing.T) {
			// 0x0a20 = 2592 W. The binary response contains both newline and space.
			data := []byte{0x10, 0x81, 0, 1, 2, 0x88, 1, 5, 0xff, 1, 0x72, 1, 0xe7, 4, 0, 0, 0x0a, 0x20}
			old := bytes.Clone(data)
			old[3] = 0
			encode := func(b []byte) string {
				if hexPayload {
					return hex.EncodeToString(b)
				}
				return string(b)
			}
			port := &transcriptPort{input: strings.NewReader(init + "OK\r\n" + response + encode(old) + "\r\n" + response + encode(data) + "\r\n")}
			m := &meter{ctx: context.Background(), port: port, hexPayload: hexPayload}
			m.source = &serialReader{meter: m}
			m.reader = bufio.NewReader(m.source)
			cfg := config{RouteID: strings.Repeat("0", 32), RoutePassword: "REPLACE_ME12"}
			if err := m.connect(cfg); err != nil {
				t.Fatal(err)
			}
			if watts, err := m.watts(); watts != 2592 || err != nil {
				t.Fatalf("watts = %d, error = %v", watts, err)
			}
			want := "SKSENDTO 1 " + address + " 0E1A 1 0 000E " +
				"\x10\x81\x00\x01\x05\xff\x01\x02\x88\x01\x62\x01\xe7\x00"
			if !strings.HasSuffix(port.output.String(), want) {
				t.Fatal("unexpected E7 request")
			}
		})
	}
}

func TestIdentify(t *testing.T) {
	for _, tc := range []struct {
		reply string
		ok    bool
	}{
		{"SKVER\r\nEVER 1.5.2\r\nOK\r\n", true},
		{"OK\r\n", false},
		{"FAIL ER04\r\n", false},
	} {
		port := &transcriptPort{input: strings.NewReader(tc.reply)}
		m := &meter{ctx: context.Background(), port: port}
		m.source = &serialReader{meter: m}
		m.reader = bufio.NewReader(m.source)
		if err := m.identify(); (err == nil) != tc.ok {
			t.Errorf("identify reply %q = %v", tc.reply, err)
		}
		if got := port.output.String(); got != "SKVER\r\n" {
			t.Errorf("identify sent %q", got)
		}
	}
}
