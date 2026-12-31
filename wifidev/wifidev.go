// Package wifidev implements the GRBL-over-WiFi discovery and address
// handling used by the main app's WiFi device connection.
package wifidev

import (
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultPort is the raw TCP (Telnet) port the BtWriter WiFi firmware listens
// on; it speaks the same GRBL protocol as the USB serial port.
const DefaultPort = 23

// Device is one LAN host that answered the GRBL status query.
type Device struct {
	IP     string `json:"ip"`
	Port   int    `json:"port"`
	Status string `json:"status"`
}

// NormalizeTarget accepts "192.168.0.1", "192.168.0.1:23",
// "tcp://192.168.0.1:23", "http://grblesp.local/" and returns host and port.
func NormalizeTarget(raw string, port int) (string, int, error) {
	h := strings.TrimSpace(raw)
	for _, p := range []string{"tcp://", "TCP://", "http://", "https://"} {
		h = strings.TrimPrefix(h, p)
	}
	h = strings.TrimSuffix(h, "/")
	if h == "" {
		return "", 0, errors.New("请输入写字机的 IP 地址（默认热点地址 192.168.0.1）")
	}
	if host, p, err := net.SplitHostPort(h); err == nil {
		h = host
		if n, e := strconv.Atoi(p); e == nil && n > 0 && n < 65536 {
			port = n
		}
	}
	if h == "" {
		return "", 0, errors.New("IP 地址格式不正确")
	}
	if port <= 0 || port > 65535 {
		port = DefaultPort
	}
	if net.ParseIP(h) == nil {
		for _, r := range h {
			ok := r == '.' || r == '-' || r == '_' ||
				(r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
			if !ok {
				return "", 0, fmt.Errorf("IP 地址格式不正确: %s", raw)
			}
		}
	}
	return h, port, nil
}

// ScanTargets lists candidate IPv4 hosts on every active non-loopback
// interface's /24, plus the factory hotspot address 192.168.0.1.
func ScanTargets() []string {
	seen := map[string]bool{}
	var out []string
	add := func(ip net.IP) {
		if ip == nil || ip.To4() == nil {
			return
		}
		s := ip.String()
		if s == "0.0.0.0" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, ad := range addrs {
			ipNet, ok := ad.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			base := ip4.Mask(net.CIDRMask(24, 32))
			for i := 1; i <= 254; i++ {
				cand := make(net.IP, 4)
				copy(cand, base)
				cand[3] = byte(i)
				add(cand)
			}
		}
	}
	add(net.ParseIP("192.168.0.1"))
	return out
}

// Probe dials ip:port and sends the GRBL realtime status query "?". A
// GRBL-style "<State|...>" reply confirms the port belongs to a writer.
func Probe(ip string, port int, timeout time.Duration) (string, bool) {
	c, err := net.DialTimeout("tcp", net.JoinHostPort(ip, strconv.Itoa(port)), timeout)
	if err != nil {
		return "", false
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(700 * time.Millisecond))
	if _, err := c.Write([]byte("?\n")); err != nil {
		return "", false
	}
	buf := make([]byte, 256)
	var acc []byte
	for len(acc) < 1024 {
		n, err := c.Read(buf)
		if n > 0 {
			acc = append(acc, buf[:n]...)
			if strings.Contains(string(acc), ">") {
				break
			}
		}
		if err != nil {
			break
		}
	}
	s := string(acc)
	i := strings.Index(s, "<")
	if i < 0 {
		return "", false
	}
	j := strings.Index(s[i:], ">")
	if j <= 1 {
		return "", false
	}
	state := strings.TrimSpace(s[i+1 : i+j])
	if k := strings.Index(state, "|"); k >= 0 {
		state = state[:k]
	}
	return state, true
}

// Scan scans the local /24 subnet(s) for GRBL devices listening on port
// (23 when <= 0) and returns the ones that answered the GRBL status query.
func Scan(port int) []Device {
	if port <= 0 {
		port = DefaultPort
	}
	targets := ScanTargets()
	res := make([]Device, 0)
	var mu sync.Mutex
	sem := make(chan struct{}, 128)
	var wg sync.WaitGroup
	for _, ip := range targets {
		wg.Add(1)
		sem <- struct{}{}
		go func(ip string) {
			defer wg.Done()
			defer func() { <-sem }()
			state, ok := Probe(ip, port, 220*time.Millisecond)
			if !ok {
				return
			}
			mu.Lock()
			res = append(res, Device{IP: ip, Port: port, Status: state})
			mu.Unlock()
		}(ip)
	}
	wg.Wait()
	sort.Slice(res, func(i, j int) bool {
		a, b := net.ParseIP(res[i].IP).To4(), net.ParseIP(res[j].IP).To4()
		if a == nil || b == nil {
			return res[i].IP < res[j].IP
		}
		for k := 0; k < 4; k++ {
			if a[k] != b[k] {
				return a[k] < b[k]
			}
		}
		return false
	})
	return res
}
