//go:build windows

package engine

import (
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestOpenSerialDCBLayout(t *testing.T) {
	var port string
	for _, p := range ListPorts() {
		dev := portDevicePath(p)
		low := strings.ToLower(dev)
		// Skip Bluetooth modems and com0com virtual pairs: they are not real
		// USB-serial GRBL boards and a handshake on a peerless virtual pair
		// would block waiting for an "ok" that never comes.
		if dev == "" || strings.Contains(low, "bth") || strings.Contains(low, "com0com") {
			continue
		}
		port = p
		break
	}
	if port == "" {
		t.Skip("no non-bluetooth COM port available")
	}
	conn, err := OpenSerial(port, 115200)
	if err != nil {
		t.Skipf("cannot open %s: %v", port, err)
	}
	defer conn.Close()
	var dcb windows.DCB
	dcb.DCBlength = sizeofDCB
	if err := windows.GetCommState(conn.(*WinSerial).handle, &dcb); err != nil {
		t.Fatal(err)
	}
	if dcb.BaudRate != 115200 || dcb.ByteSize != 8 || dcb.Parity != 0 || dcb.StopBits != 0 {
		t.Fatalf("bad DCB on %s: baud=%d bytesize=%d parity=%d stopbits=%d flags=0x%x",
			port, dcb.BaudRate, dcb.ByteSize, dcb.Parity, dcb.StopBits, dcb.Flags)
	}
	const wantFlags = 0x00000001 | 0x00000010 | 0x00001000
	if dcb.Flags&wantFlags != wantFlags {
		t.Fatalf("DTR/RTS/binary flags not set on %s: 0x%x", port, dcb.Flags)
	}
}

// TestGRBLRealDeviceHandshake talks to a real GRBL board on the first
// non-bluetooth COM port. It is skipped only when no such port exists or it
// cannot be opened; once opened, the board must answer "ok".
func TestGRBLRealDeviceHandshake(t *testing.T) {
	var port string
	for _, p := range ListPorts() {
		dev := portDevicePath(p)
		low := strings.ToLower(dev)
		// Skip Bluetooth modems and com0com virtual pairs: they are not real
		// USB-serial GRBL boards and a handshake on a peerless virtual pair
		// would block waiting for an "ok" that never comes.
		if dev == "" || strings.Contains(low, "bth") || strings.Contains(low, "com0com") {
			continue
		}
		port = p
		break
	}
	if port == "" {
		t.Skip("no non-bluetooth COM port available")
	}
	w := NewGRBLWorker(nil)
	if err := w.Connect(port, 115200); err != nil {
		t.Skipf("cannot open %s (in use?): %v", port, err)
	}
	defer w.Disconnect()
	resp, err := w.SendLine("G21")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(resp), "ok") {
		t.Fatalf("GRBL device on %s did not acknowledge G21: %q", port, resp)
	}
}
