//go:build windows

package engine

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// WinSerial is a Win32 serial port backed by golang.org/x/sys/windows (no cgo).
type WinSerial struct {
	handle   windows.Handle
	mu       sync.Mutex
	deadline time.Time
}

// ListPorts enumerates active COM ports from the Windows SERIALCOMM registry
// map. Probing COM1..COM128 with CreateFile took >5s on machines with virtual
// or Bluetooth serial devices; the registry read is ~2ms.
func ListPorts() []string {
	seen := map[string]bool{}
	var ports []string
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DEVICEMAP\SERIALCOMM`, registry.QUERY_VALUE); err == nil {
		if names, err := k.ReadValueNames(0); err == nil {
			for _, n := range names {
				val, _, err := k.GetStringValue(n)
				if err != nil {
					continue
				}
				val = strings.TrimSpace(val)
				if strings.HasPrefix(strings.ToUpper(val), "COM") && !seen[val] {
					seen[val] = true
					ports = append(ports, val)
				}
			}
		}
		_ = k.Close()
	}
	if len(ports) == 0 {
		// Fallback for systems without SERIALCOMM entries.
		for i := 1; i <= 16; i++ {
			name := fmt.Sprintf("COM%d", i)
			path, err := windows.UTF16PtrFromString(`\\.\` + name)
			if err != nil {
				continue
			}
			h, err := windows.CreateFile(path, windows.GENERIC_READ|windows.GENERIC_WRITE,
				0, nil, windows.OPEN_EXISTING, 0, 0)
			if err != nil {
				continue
			}
			var dcb windows.DCB
			dcb.DCBlength = sizeofDCB
			if windows.GetCommState(h, &dcb) == nil {
				ports = append(ports, name)
			}
			_ = windows.CloseHandle(h)
		}
	}
	sort.Strings(ports)
	return ports
}

// portDevicePath looks up the underlying NT device path for a COM name from
// HARDWARE\DEVICEMAP\SERIALCOMM, e.g. "COM3" -> "\Device\BthModem0".
func portDevicePath(port string) string {
	want := strings.ToUpper(strings.TrimSpace(port))
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DEVICEMAP\SERIALCOMM`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	names, err := k.ReadValueNames(0)
	if err != nil {
		return ""
	}
	for _, n := range names {
		val, _, err := k.GetStringValue(n)
		if err == nil && strings.ToUpper(strings.TrimSpace(val)) == want {
			return n
		}
	}
	return ""
}

// serialTimeouts mirrors pyserial's Serial(port, baud, timeout=2) settings:
// wait until data arrives then at most 2s more, and return 0 bytes after 2s
// when the line is idle. (The old 20/5/1000 combo made an idle ReadFile block
// for 5*4096+1000 ≈ 21.5s with a nil error, trapping bufio.ReadString forever.)
func serialTimeouts(readConstantMS uint32) windows.CommTimeouts {
	return windows.CommTimeouts{
		ReadIntervalTimeout:        0xFFFFFFFF,
		ReadTotalTimeoutMultiplier: 0xFFFFFFFF,
		ReadTotalTimeoutConstant:   readConstantMS,
	}
}

// OpenSerial opens a COM port with 8N1 and the requested baud rate, matching
// pyserial's DCB settings: Flags = fBinary | fDtrControlEnable |
// fRtsControlEnable (0x1011), ByteSize = 8, Parity = 0, StopBits = 0
// (ONESTOPBIT; 1 means ONE5STOPBITS on Win32).
func OpenSerial(port string, baud int) (SerialConn, error) {
	name := port
	if !strings.HasPrefix(strings.ToUpper(name), `\\.\`) {
		name = `\\.\` + name
	}
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE,
		0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		if dev := portDevicePath(port); strings.Contains(strings.ToLower(dev), "bth") {
			return nil, fmt.Errorf("端口 %s 是蓝牙虚拟串口（%s），不是写字机的 USB 串口。请在「连接设备」中改选 USB 转串口对应的 COM 号（设备管理器 → 端口(COM 和 LPT) 中带 USB-SERIAL / CH340 / PL2303 的那一项）", port, dev)
		}
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.Errno(121)) {
			return nil, fmt.Errorf("打开串口 %s 失败: %w（端口被其它程序占用、无访问权限或设备未就绪。请关闭正在使用该串口的程序、确认选的是 USB 串口而不是蓝牙端口，必要时重新插拔 USB 线）", port, err)
		}
		return nil, fmt.Errorf("打开串口 %s 失败: %w", port, err)
	}
	var dcb windows.DCB
	dcb.DCBlength = sizeofDCB
	if err := windows.GetCommState(h, &dcb); err != nil {
		_ = windows.CloseHandle(h)
		return nil, fmt.Errorf("读取串口 %s 参数失败: %w", port, err)
	}
	dcb.BaudRate = uint32(baud)
	dcb.ByteSize = 8
	dcb.Parity = 0
	dcb.StopBits = 0 // ONESTOPBIT = 0; 1 means ONE5STOPBITS on Win32
	const (
		fBinary           = 0x00000001
		fDtrControlEnable = 0x00000010
		fRtsControlEnable = 0x00001000
	)
	dcb.Flags = fBinary | fDtrControlEnable | fRtsControlEnable
	if err := windows.SetCommState(h, &dcb); err != nil {
		_ = windows.CloseHandle(h)
		return nil, fmt.Errorf("设置串口 %s 参数失败: %w", port, err)
	}
	_ = windows.EscapeCommFunction(h, windows.SETDTR)
	_ = windows.EscapeCommFunction(h, windows.SETRTS)
	to := serialTimeouts(2000)
	if err := windows.SetCommTimeouts(h, &to); err != nil {
		_ = windows.CloseHandle(h)
		return nil, fmt.Errorf("设置串口 %s 超时失败: %w", port, err)
	}
	_ = windows.PurgeComm(h, windows.PURGE_RXCLEAR|windows.PURGE_TXCLEAR)
	return &WinSerial{handle: h}, nil
}

const sizeofDCB = 28 // Win32 DCB struct size in bytes (x64/x86 identical)

func (s *WinSerial) Read(buf []byte) (int, error) {
	s.mu.Lock()
	dl := s.deadline
	s.mu.Unlock()
	if !dl.IsZero() && time.Now().After(dl) {
		return 0, os.ErrDeadlineExceeded
	}
	var done uint32
	if err := windows.ReadFile(s.handle, buf, &done, nil); err != nil {
		return int(done), err
	}
	if done == 0 {
		// CommTimeouts expired with no bytes: report a timeout instead of
		// (0, nil), which makes bufio.Reader.ReadString spin forever.
		return 0, os.ErrDeadlineExceeded
	}
	return int(done), nil
}

// SetReadDeadline lets readResponse() bound blocking reads on serial ports too.
func (s *WinSerial) SetReadDeadline(t time.Time) error {
	s.mu.Lock()
	s.deadline = t
	s.mu.Unlock()
	ms := uint32(2000)
	if !t.IsZero() {
		rem := time.Until(t)
		if rem <= 0 {
			ms = 1
		} else if rem < 2000*time.Millisecond {
			ms = uint32(rem / time.Millisecond)
			if ms < 1 {
				ms = 1
			}
		}
	}
	to := serialTimeouts(ms)
	s.mu.Lock()
	h := s.handle
	s.mu.Unlock()
	if h != 0 {
		_ = windows.SetCommTimeouts(h, &to)
	}
	return nil
}

func (s *WinSerial) Write(data []byte) (int, error) {
	var done uint32
	if err := windows.WriteFile(s.handle, data, &done, nil); err != nil {
		return int(done), err
	}
	return int(done), nil
}

func (s *WinSerial) Close() error {
	s.mu.Lock()
	h := s.handle
	s.handle = 0
	s.mu.Unlock()
	if h == 0 {
		return nil
	}
	return windows.CloseHandle(h)
}
