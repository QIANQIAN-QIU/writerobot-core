package engine

import (
	"bufio"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPauseResumeRealtimeBytes(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	var mu sync.Mutex
	var raw []byte
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		br := bufio.NewReader(c)
		for {
			b, err := br.ReadByte()
			if err != nil {
				return
			}
			mu.Lock()
			raw = append(raw, b)
			mu.Unlock()
			if b == '\n' {
				time.Sleep(10 * time.Millisecond)
				_, _ = c.Write([]byte("ok\n"))
			}
		}
	}()

	w := NewGRBLWorker(nil)
	if err := w.Connect("tcp://"+ln.Addr().String(), 115200); err != nil {
		t.Fatal(err)
	}
	defer w.Disconnect()
	lines := make([]string, 20)
	for i := range lines {
		lines[i] = fmt.Sprintf("G1 X%d Y0", i)
	}
	if err := w.StartSend(lines); err != nil {
		t.Fatal(err)
	}
	time.Sleep(40 * time.Millisecond)
	w.Pause()
	if !w.GetStatus().Paused {
		t.Fatal("status not paused after Pause()")
	}
	time.Sleep(250 * time.Millisecond)
	w.Resume()
	if w.GetStatus().Paused {
		t.Fatal("Resume() did not clear paused flag")
	}
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) && w.IsSending() {
		time.Sleep(20 * time.Millisecond)
	}
	if w.IsSending() {
		t.Fatalf("send did not finish after Resume: %+v", w.GetStatus())
	}
	mu.Lock()
	got := string(raw)
	mu.Unlock()
	if strings.Contains(got, "!\n") || strings.Contains(got, "~\n") {
		t.Fatalf("realtime commands must be single bytes, got trailing newline: %q", got)
	}
	if !strings.Contains(got, "!") || !strings.Contains(got, "~") {
		t.Fatalf("pause/resume bytes missing: %q", got)
	}
}

func TestResumeContinuesAfterStop(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var mu sync.Mutex
	got := map[string]int{}
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		br := bufio.NewReader(c)
		var line strings.Builder
		for {
			b, err := br.ReadByte()
			if err != nil {
				return
			}
			if b == '!' || b == '~' {
				continue
			}
			if b == '\n' {
				s := strings.TrimSpace(line.String())
				line.Reset()
				if s != "" {
					mu.Lock()
					got[s]++
					mu.Unlock()
					time.Sleep(5 * time.Millisecond)
					_, _ = c.Write([]byte("ok\n"))
				}
				continue
			}
			line.WriteByte(b)
		}
	}()
	w := NewGRBLWorker(nil)
	if err := w.Connect("tcp://"+ln.Addr().String(), 115200); err != nil {
		t.Fatal(err)
	}
	defer w.Disconnect()
	lines := make([]string, 20)
	for i := range lines {
		lines[i] = fmt.Sprintf("G1 X%d Y0", i)
	}
	if err := w.StartSend(lines); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	w.Stop()
	for i := 0; i < 100 && w.IsSending(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	w.Resume()
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) && w.IsSending() {
		time.Sleep(10 * time.Millisecond)
	}
	if w.IsSending() {
		t.Fatalf("send did not finish after stop+resume: %+v", w.GetStatus())
	}
	mu.Lock()
	defer mu.Unlock()
	for i := 0; i < 20; i++ {
		k := fmt.Sprintf("G1 X%d Y0", i)
		if got[k] == 0 {
			t.Fatalf("line %q missing after stop+resume", k)
		}
	}
}

func TestFinishActionSettingRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setting.ini")
	s := DefaultSettings()
	if s.FinishAction != "home" {
		t.Fatalf("default finish_action = %q, want home", s.FinishAction)
	}
	s.FinishAction = "stay"
	if err := SaveSettings(path, s); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.FinishAction != "stay" {
		t.Fatalf("finish_action roundtrip = %q, want stay", loaded.FinishAction)
	}
	// Unknown values fall back to "home".
	bad := DefaultSettings()
	bad.FinishAction = "nonsense"
	if err := SaveSettings(path, bad); err != nil {
		t.Fatal(err)
	}
	loaded, err = LoadSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.FinishAction != "home" {
		t.Fatalf("invalid finish_action = %q, want home fallback", loaded.FinishAction)
	}
}
