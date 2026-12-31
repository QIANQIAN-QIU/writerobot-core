package engine

import (
	"bufio"
	"fmt"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	rePosX = regexp.MustCompile(`X([-\d.]+)`)
	rePosY = regexp.MustCompile(`Y([-\d.]+)`)
	rePosZ = regexp.MustCompile(`Z([-\d.]+)`)
)

// SerialConn is the minimal byte-oriented serial interface.
type SerialConn interface {
	Read([]byte) (int, error)
	Write([]byte) (int, error)
	Close() error
}

// EmitFunc delivers asynchronous events to the Wails frontend.
type EmitFunc func(event string, data interface{})

// GRBLWorker owns the serial port exclusively on a background goroutine.
// Serial I/O never runs on the UI thread; flow control waits for "ok" per line.
type GRBLWorker struct {
	ioMu     sync.Mutex
	mu       sync.Mutex
	conn     SerialConn
	portName string
	baud     int
	connected bool
	sending  bool
	paused   bool
	status   string
	pos      [3]float64
	sent     int
	total    int
	emit     EmitFunc
	stopCh   chan struct{}
	reader   *bufio.Reader
	lastLines []string // last job lines, kept so Resume() can continue after Stop()
}

// NewGRBLWorker creates an idle controller.
func NewGRBLWorker(emit EmitFunc) *GRBLWorker {
	return &GRBLWorker{emit: emit, status: "未连接"}
}

func (w *GRBLWorker) event(name string, data interface{}) {
	if w.emit != nil {
		w.emit(name, data)
	}
}

// Status is a snapshot of connection and sending state.
type GRBLStatus struct {
	Connected bool    `json:"connected"`
	Port      string  `json:"port"`
	Baud      int     `json:"baud"`
	Status    string  `json:"status"`
	Sending   bool    `json:"sending"`
	Paused    bool    `json:"paused"`
	Sent      int     `json:"sent"`
	Total     int     `json:"total"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Z         float64 `json:"z"`
}

// GetStatus returns a thread-safe status snapshot.
func (w *GRBLWorker) GetStatus() GRBLStatus {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.getStatusLocked()
}

// getStatusLocked builds a status snapshot while w.mu is already held.
func (w *GRBLWorker) getStatusLocked() GRBLStatus {
	return GRBLStatus{
		Connected: w.connected, Port: w.portName, Baud: w.baud, Status: w.status,
		Sending: w.sending, Paused: w.paused, Sent: w.sent, Total: w.total,
		X: w.pos[0], Y: w.pos[1], Z: w.pos[2],
	}
}

// Connect opens the port and initialises GRBL (G21, G90, G92 X0 Y0 Z0).
func (w *GRBLWorker) Connect(port string, baud int) error {
	if baud <= 0 {
		baud = 115200
	}
	var conn SerialConn
	var err error
	if strings.HasPrefix(strings.ToLower(port), "tcp://") {
		addr := strings.TrimPrefix(port, "tcp://")
		conn, err = net.DialTimeout("tcp", addr, 3*time.Second)
		if err != nil {
			err = fmt.Errorf("连接网络设备 %s 失败: %w", addr, err)
		}
	} else {
		conn, err = OpenSerial(port, baud)
	}
	if err != nil {
		w.event("grbl:error", err.Error())
		return err
	}
	w.mu.Lock()
	w.conn = conn
	w.reader = bufio.NewReader(conn)
	w.portName = port
	w.baud = baud
	w.connected = true
	w.pos = [3]float64{}
	w.status = "已连接"
	w.mu.Unlock()

	// Drain boot banner.
	time.Sleep(200 * time.Millisecond)
	_, _ = w.readResponse()
	for _, cmd := range []string{"G21", "G90", "G92 X0 Y0 Z0"} {
		_, err := w.SendLine(cmd)
		if err != nil {
			_ = w.Disconnect()
			return err
		}
	}
	w.event("grbl:status", "已连接")
	w.event("grbl:position", w.GetStatus())
	return nil
}

// Disconnect closes the serial port.
func (w *GRBLWorker) Disconnect() error {
	w.Stop()
	w.mu.Lock()
	c := w.conn
	w.conn = nil
	w.connected = false
	w.status = "已断开"
	w.mu.Unlock()
	if c != nil {
		_ = c.Close()
	}
	w.event("grbl:status", "已断开")
	return nil
}

func (w *GRBLWorker) readResponse() (string, error) {
	w.mu.Lock()
	connected := w.connected
	reader := w.reader
	c := w.conn
	w.mu.Unlock()
	if !connected || reader == nil {
		return "", fmt.Errorf("设备未连接")
	}
	var lines []string
	deadline := time.Now().Add(3 * time.Second)
	if dc, ok := c.(interface{ SetReadDeadline(time.Time) error }); ok {
		_ = dc.SetReadDeadline(deadline)
		defer func() { _ = dc.SetReadDeadline(time.Time{}) }()
	}
	for time.Now().Before(deadline) {
		line, err := reader.ReadString('\n')
		if line != "" {
			s := strings.TrimSpace(line)
			if s != "" {
				lines = append(lines, s)
				low := strings.ToLower(s)
				if strings.Contains(low, "ok") || strings.Contains(low, "error") {
					return strings.Join(lines, "\n"), nil
				}
			}
		}
		if err != nil {
			if len(lines) > 0 {
				return strings.Join(lines, "\n"), nil
			}
			return "", nil // timeout is normal between commands
		}
	}
	return strings.Join(lines, "\n"), nil
}

// SendLine writes one G-code line and waits for GRBL's "ok" acknowledgement.
func (w *GRBLWorker) SendLine(line string) (string, error) {
	w.ioMu.Lock()
	defer w.ioMu.Unlock()
	return w.sendLineLocked(line)
}

func (w *GRBLWorker) sendLineLocked(line string) (string, error) {
	cmd := strings.TrimSpace(line)
	w.mu.Lock()
	c := w.conn
	connected := w.connected
	w.mu.Unlock()
	if !connected || c == nil {
		return "", fmt.Errorf("设备未连接")
	}
	if cmd == "" || strings.HasPrefix(cmd, ";") {
		return "", nil
	}
	if _, err := c.Write([]byte(cmd + "\n")); err != nil {
		w.event("grbl:error", fmt.Sprintf("发送失败：%v", err))
		return "", err
	}
	w.trackPosition(cmd)
	resp, err := w.readResponse()
	if resp != "" {
		w.event("grbl:response", resp)
	}
	return resp, err
}

func (w *GRBLWorker) trackPosition(line string) {
	if !strings.HasPrefix(line, "G0") && !strings.HasPrefix(line, "G1") {
		return
	}
	w.mu.Lock()
	if m := rePosX.FindStringSubmatch(line); m != nil {
		w.pos[0], _ = strconv.ParseFloat(m[1], 64)
	}
	if m := rePosY.FindStringSubmatch(line); m != nil {
		w.pos[1], _ = strconv.ParseFloat(m[1], 64)
	}
	if m := rePosZ.FindStringSubmatch(line); m != nil {
		w.pos[2], _ = strconv.ParseFloat(m[1], 64)
	}
	status := w.getStatusLocked()
	w.mu.Unlock()
	w.event("grbl:position", status)
}

// StartSend starts streaming G-code lines in a background goroutine.
func (w *GRBLWorker) StartSend(lines []string) error {
	w.mu.Lock()
	if !w.connected {
		w.mu.Unlock()
		return fmt.Errorf("设备未连接")
	}
	if w.sending {
		w.mu.Unlock()
		return fmt.Errorf("已有书写任务进行中")
	}
	stop := make(chan struct{})
	w.stopCh = stop
	w.lastLines = append([]string(nil), lines...)
	w.sending = true
	w.paused = false
	w.sent = 0
	w.total = len(lines)
	w.status = "发送中"
	w.mu.Unlock()

	go func() {
		completed := false
		defer func() {
			w.mu.Lock()
			current := w.stopCh == stop
			if current {
				w.sending = false
				w.paused = false
				if completed {
					if w.status == "发送中" || w.status == "已暂停" {
						w.status = "发送完成"
					}
				} else if w.status == "发送中" || w.status == "已暂停" {
					w.status = "已停止"
				}
			}
			st := w.getStatusLocked()
			w.mu.Unlock()
			if !current {
				return // superseded by a newer job (Resume after Stop)
			}
			w.event("grbl:status", st.Status)
			if completed {
				w.event("grbl:finished", st)
			} else {
				w.event("grbl:stopped", st)
			}
		}()
		for i, line := range lines {
			select {
			case <-stop:
				return
			default:
			}
			for {
				w.mu.Lock()
				paused, active := w.paused, w.sending
				w.mu.Unlock()
				if !paused || !active {
					break
				}
				select {
				case <-stop:
					return
				case <-time.After(100 * time.Millisecond):
				}
			}
			select {
			case <-stop:
				return
			default:
			}
			if _, err := w.SendLine(line); err != nil {
				w.event("grbl:error", err.Error())
				return
			}
			w.mu.Lock()
			current := w.stopCh == stop
			if current {
				w.sent = i + 1
			}
			w.mu.Unlock()
			if !current {
				return // superseded by a newer job
			}
			w.event("grbl:progress", map[string]int{"sent": i + 1, "total": len(lines)})
		}
		completed = true
	}()
	return nil
}

// Pause sends GRBL feed-hold (!) and pauses the stream. GRBL real-time
// commands are single bytes: appending "\n" makes GRBL treat it as an empty
// line and emit extra "ok"s that desynchronise the send queue.
func (w *GRBLWorker) Pause() {
	w.mu.Lock()
	if !w.connected {
		w.mu.Unlock()
		return
	}
	w.paused = true
	w.status = "已暂停"
	c := w.conn
	w.mu.Unlock()
	if c != nil {
		_, _ = c.Write([]byte("!"))
	}
	w.event("grbl:status", "已暂停")
}

// Resume sends GRBL cycle-start (~) and resumes the stream.
func (w *GRBLWorker) Resume() {
	w.mu.Lock()
	if !w.connected {
		w.mu.Unlock()
		return
	}
	if w.sending && w.paused {
		w.paused = false
		w.status = "发送中"
		c := w.conn
		w.mu.Unlock()
		if c != nil {
			_, _ = c.Write([]byte("~"))
		}
		w.event("grbl:status", "发送中")
		return
	}
	// After Stop(): continue the remaining lines from where it stopped.
	if !w.sending && len(w.lastLines) > 0 && w.sent < len(w.lastLines) {
		rest := append([]string(nil), w.lastLines[w.sent:]...)
		w.mu.Unlock()
		_ = w.StartSend(rest)
		return
	}
	w.mu.Unlock()
}

// Stop cancels the current stream.
func (w *GRBLWorker) Stop() {
	w.mu.Lock()
	ch := w.stopCh
	w.sending = false
	w.paused = false
	if w.status == "发送中" || w.status == "已暂停" {
		w.status = "已停止"
	}
	w.mu.Unlock()
	if ch != nil {
		select {
		case <-ch:
		default:
			close(ch)
		}
	}
	w.event("grbl:status", "已停止")
}

func (w *GRBLWorker) emitPosition() {
	w.event("grbl:position", w.GetStatus())
}

// SetPos updates the tracked software position and emits it (used after origin moves).
func (w *GRBLWorker) SetPos(x, y, z float64) {
	w.mu.Lock()
	w.pos = [3]float64{x, y, z}
	w.mu.Unlock()
	w.emitPosition()
}

// IsSending reports whether a G-code stream is active.
func (w *GRBLWorker) IsSending() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.sending
}

// IsConnected reports whether the port is open.
func (w *GRBLWorker) IsConnected() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.connected
}

func (w *GRBLWorker) writeRaw(s string) {
	w.mu.Lock()
	c := w.conn
	w.mu.Unlock()
	if c != nil {
		_, _ = c.Write([]byte(s))
	}
}

// Jog mirrors HardwareWorker.jog: software-tracked absolute G0 moves.
func (w *GRBLWorker) Jog(dx, dy, dz, feed float64) {
	w.mu.Lock()
	w.pos[0] += dx
	w.pos[1] += dy
	w.pos[2] += dz
	x, y, z := w.pos[0], w.pos[1], w.pos[2]
	w.mu.Unlock()
	if dx != 0 || dy != 0 {
		_, _ = w.SendLine(fmt.Sprintf("G0 X%.2f Y%.2f F%d", x, y, int(feed)))
	}
	if dz != 0 {
		_, _ = w.SendLine(fmt.Sprintf("G0 Z%.2f", z))
	}
	w.emitPosition()
}

// PenDown sets pen Z to the configured down depth.
func (w *GRBLWorker) PenDown(z float64) {
	w.mu.Lock()
	w.pos[2] = z
	w.mu.Unlock()
	_, _ = w.SendLine(fmt.Sprintf("G0 Z%.2f", z))
	w.emitPosition()
}

// PenUp lifts the pen to the configured safe Z.
func (w *GRBLWorker) PenUp(z float64) {
	w.mu.Lock()
	w.pos[2] = z
	w.mu.Unlock()
	_, _ = w.SendLine(fmt.Sprintf("G0 Z%.2f", z))
	w.emitPosition()
}

// Home lifts to Z0 then returns X0 Y0 at F3000.
func (w *GRBLWorker) Home() {
	w.mu.Lock()
	w.pos = [3]float64{}
	w.mu.Unlock()
	_, _ = w.SendLine("G0 Z0")
	_, _ = w.SendLine("G0 X0 Y0 F3000")
	w.emitPosition()
}

// SetOrigin zeroes the device origin (G92 X0 Y0 Z0).
func (w *GRBLWorker) SetOrigin() {
	w.mu.Lock()
	w.pos = [3]float64{}
	w.mu.Unlock()
	_, _ = w.SendLine("G92 X0 Y0 Z0")
	w.emitPosition()
}

// SetOriginAt shifts coordinates so (x,y,z) becomes the new origin.
func (w *GRBLWorker) SetOriginAt(x, y, z float64) {
	w.mu.Lock()
	w.pos = [3]float64{x, y, z}
	w.mu.Unlock()
	_, _ = w.SendLine(fmt.Sprintf("G92 X%.2f Y%.2f Z%.2f", x, y, z))
	w.emitPosition()
}

// EmergencyStop sends feed hold then a soft reset, cancelling any stream.
func (w *GRBLWorker) EmergencyStop() {
	w.mu.Lock()
	ch := w.stopCh
	w.sending = false
	w.paused = false
	w.status = "紧急停止"
	w.mu.Unlock()
	if ch != nil {
		select {
		case <-ch:
		default:
			close(ch)
		}
	}
	w.writeRaw("!\n")
	time.Sleep(100 * time.Millisecond)
	w.writeRaw("\x18\n")
	w.event("grbl:status", "紧急停止")
}

// ReadFirmwareParams sends `$$` and parses `$key=value` responses until `ok`.
func (w *GRBLWorker) ReadFirmwareParams() (map[int]float64, error) {
	w.ioMu.Lock()
	defer w.ioMu.Unlock()
	w.mu.Lock()
	connected, c, reader := w.connected, w.conn, w.reader
	w.mu.Unlock()
	if !connected || c == nil || reader == nil {
		return nil, fmt.Errorf("设备未连接")
	}
	if _, err := c.Write([]byte("$$\n")); err != nil {
		return nil, err
	}
	var lines []string
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		line, err := reader.ReadString('\n')
		s := strings.TrimSpace(line)
		if s != "" {
			if strings.HasPrefix(s, "ok") {
				break
			}
			lines = append(lines, s)
		}
		if err != nil {
			if len(lines) > 0 {
				break
			}
			return nil, err
		}
	}
	return ParseFirmwareParams(lines), nil
}

// WriteFirmwareParams sends `$key=value` for each changed param, sorted by key.
func (w *GRBLWorker) WriteFirmwareParams(params map[int]float64) {
	keys := make([]int, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	for _, k := range keys {
		_, _ = w.SendLine(FormatFirmwareParamCommand(k, params[k]))
		time.Sleep(50 * time.Millisecond)
	}
}

// RequestStatus sends `?` and parses the `<State|...>` report.
func (w *GRBLWorker) RequestStatus() string {
	w.ioMu.Lock()
	defer w.ioMu.Unlock()
	w.mu.Lock()
	connected, c, reader := w.connected, w.conn, w.reader
	w.mu.Unlock()
	if !connected || c == nil || reader == nil {
		return ""
	}
	_, _ = c.Write([]byte("?\n"))
	deadline := time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		line, err := reader.ReadString('\n')
		s := strings.TrimSpace(line)
		if strings.HasPrefix(s, "<") {
			if end := strings.Index(s, ">"); end > 1 {
				content := s[1:end]
				if bar := strings.Index(content, "|"); bar >= 0 {
					content = content[:bar]
				}
				w.event("grbl:status", content)
				return content
			}
		}
		if err != nil {
			break
		}
	}
	return ""
}
