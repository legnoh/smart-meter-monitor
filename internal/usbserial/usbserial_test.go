package usbserial

import "testing"

func TestSelectAdapter(t *testing.T) {
	candidates := matchingAdapters([]port{
		{path: "/dev/ttyUSB2", serial: "b", vid: adapterVID, pid: adapterPID},
		{path: "/dev/ttyUSB1", serial: "a", vid: adapterVID, pid: adapterPID},
		{path: "/dev/ttyUSB1", serial: "a", vid: adapterVID, pid: adapterPID},
		{path: "/dev/ttyUSB0", serial: "other", vid: adapterVID, pid: 0x6001},
	})
	if len(candidates) != 2 {
		t.Fatalf("candidates = %v", candidates)
	}
	if _, err := selectAdapter(candidates, ""); err == nil {
		t.Fatal("ambiguous selection succeeded")
	}
	if _, err := selectAdapter(candidates, "unknown"); err == nil {
		t.Fatal("unknown USB serial number matched")
	}
	if a, err := selectAdapter(candidates, "b"); err != nil || a.Path != "/dev/ttyUSB2" {
		t.Fatalf("selected %v, %v", a, err)
	}
	if a, err := selectAdapter(candidates[:1], ""); err != nil || a.Path != "/dev/ttyUSB1" {
		t.Fatalf("selected %v, %v", a, err)
	}
}
