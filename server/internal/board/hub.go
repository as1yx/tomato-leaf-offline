package board

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Event names of the stream.
const (
	EventFrame  = "frame"
	EventResult = "result"
	EventStatus = "status"
)

// Event is one message of the server sent event stream.
type Event struct {
	Name string
	Data []byte
}

// Result is the board side result of one inference.
type Result struct {
	Source      string   `json:"source"`
	Engine      string   `json:"engine"`
	Label       string   `json:"label"`
	Unhealthy   *float64 `json:"unhealthy"`
	Lesion      *float64 `json:"lesion"`
	Fresh       bool     `json:"fresh"`
	ElapsedMs   *float64 `json:"elapsedMs"`
	Frame       int      `json:"frame"`
	HealthRuns  int      `json:"healthRuns"`
	SymptomRuns int      `json:"symptomRuns"`
	ResultTime  string   `json:"resultTime"`
	FrameTime   *string  `json:"frameTime"`
	Profile     *Profile `json:"profile"`
}

// Status describes the state of the connection.
type Status struct {
	State      string `json:"state"`
	Port       string `json:"port"`
	Detail     string `json:"detail"`
	StartedBy  bool   `json:"startedByUs"`
	BoardImage bool   `json:"boardImage"`
}

// Hub owns the connection to the board and distributes the events to all
// subscribers.
type Hub struct {
	mu         sync.Mutex
	link       *Link
	clients    map[chan Event]struct{}
	state      string
	detail     string
	started    bool
	portName   string
	cancel     chan struct{}
	done       chan struct{}
	partial    string
	lastResult *Result
}

// NewHub creates an idle hub.
func NewHub() *Hub {
	return &Hub{
		clients: map[chan Event]struct{}{},
		state:   "idle",
	}
}

// State returns the current connection state.
func (h *Hub) State() Status {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.StateLocked()
}

// StateLocked returns the current state, the caller holds the lock.
func (h *Hub) StateLocked() Status {
	return Status{
		State:     h.state,
		Port:      h.portName,
		Detail:    h.detail,
		StartedBy: h.started,
		// BoardImage reports that the board is running a program this
		// application did not start, i.e. the board keeps its own image and
		// is only mirrored read-only. It is false while idle and false when
		// the packaged mirror script was started by us.
		BoardImage: h.link != nil && !h.started,
	}
}

// Connected reports whether a board is attached.
func (h *Hub) Connected() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.link != nil
}

// ErrBusy is returned when the board already runs a program.
var ErrBusy = fmt.Errorf("the board is busy")

// Attach connects to a board that already runs the mirror program. The
// program is never stopped by this application.
func (h *Hub) Attach(portName string) error {
	if h.Connected() {
		return fmt.Errorf("a board is already connected")
	}
	port, err := OpenPort(portName)
	if err != nil {
		return err
	}
	return h.attachPort(port, portName)
}

// attachPort attaches to a board that already runs the mirror program.
func (h *Hub) attachPort(port Port, portName string) error {
	// The handshake talks to the board and waits for it, so it runs
	// without the lock. Only the new state is committed under the lock.
	link := NewLink(port)
	if err := link.VerifyDescriptor(); err != nil {
		link.Close()
		return err
	}
	state, err := link.ScriptState()
	if err != nil {
		link.Close()
		return err
	}
	if state != ScriptRunning {
		link.Close()
		return fmt.Errorf("%w: the board does not run the mirror program", ErrBusy)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.link != nil {
		link.Close()
		return fmt.Errorf("a board is already connected")
	}
	h.link = link
	h.portName = portName
	h.started = false
	h.state = "connected"
	h.detail = "已连接开发板，只读镜像"
	h.cancel = make(chan struct{})
	h.done = make(chan struct{})
	go h.run(link)
	return nil
}

// Start connects to an idle board and sends the fixed RAM script.
func (h *Hub) Start(portName string, script []byte) error {
	if h.Connected() {
		return fmt.Errorf("a board is already connected")
	}
	port, err := OpenPort(portName)
	if err != nil {
		return err
	}
	return h.startPort(port, portName, script)
}

// startPort starts the packaged RAM script on an idle board.
func (h *Hub) startPort(port Port, portName string, script []byte) error {
	// The handshake talks to the board and waits for it, so it runs
	// without the lock. Only the new state is committed under the lock.
	link := NewLink(port)
	if err := link.VerifyDescriptor(); err != nil {
		link.Close()
		return err
	}
	state, err := link.ScriptState()
	if err != nil {
		link.Close()
		return err
	}
	if state == ScriptRunning {
		link.Close()
		return fmt.Errorf("%w: 0x05 启动已取消，开发板正在运行程序", ErrBusy)
	}
	if len(script) == 0 {
		link.Close()
		return fmt.Errorf("the packaged board script is missing")
	}
	if err := link.RunScript(script); err != nil {
		link.Close()
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.link != nil {
		link.Close()
		return fmt.Errorf("a board is already connected")
	}
	h.link = link
	h.portName = portName
	h.started = true
	h.state = "connected"
	h.detail = "已连接开发板，已启动本次镜像脚本"
	h.cancel = make(chan struct{})
	h.done = make(chan struct{})
	go h.run(link)
	return nil
}

// Subscribe registers a new client and returns its event channel.
func (h *Hub) Subscribe() (chan Event, func()) {
	ch := make(chan Event, 8)
	h.mu.Lock()
	h.clients[ch] = struct{}{}
	h.mu.Unlock()
	cancel := func() {
		h.mu.Lock()
		if _, ok := h.clients[ch]; ok {
			delete(h.clients, ch)
			close(ch)
		}
		h.mu.Unlock()
	}
	return ch, cancel
}

// Clients returns the number of active subscribers.
func (h *Hub) Clients() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

// Disconnect stops the subscription and releases the port. A program that
// this application did not start is never stopped.
func (h *Hub) Disconnect() error {
	h.mu.Lock()
	if h.link == nil {
		h.state = "idle"
		h.detail = "未连接"
		h.mu.Unlock()
		return nil
	}
	link := h.link
	started := h.started
	cancel := h.cancel
	h.link = nil
	h.started = false
	h.state = "idle"
	h.detail = "已断开"
	h.mu.Unlock()

	close(cancel)
	<-h.done
	if started {
		link.StopScript()
	}
	err := link.Close()
	// The subscribers have to learn that the board is gone.
	h.broadcast(EventStatus, h.State())
	return err
}

// broadcast sends an event to all subscribers.
func (h *Hub) broadcast(name string, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.clients {
		event := Event{Name: name, Data: data}
		select {
		case ch <- event:
			continue
		default:
		}
		// A slow client must not block the reader. The oldest event is
		// dropped so that the newest one, for example a state change, is
		// still delivered.
		select {
		case <-ch:
		default:
		}
		select {
		case ch <- event:
		default:
		}
	}
}

// run reads frames and telemetry until the link is closed.
func (h *Hub) run(link *Link) {
	defer close(h.done)
	for {
		select {
		case <-h.cancel:
			return
		default:
		}
		frame, err := link.ReadFrame()
		if err != nil {
			h.setState("error", fmt.Sprintf("画面读取失败: %v", err))
			return
		}
		text, err := link.Output()
		if err != nil {
			h.setState("error", fmt.Sprintf("开发板输出读取失败: %v", err))
			return
		}
		h.partial += text
		lines := strings.Split(h.partial, "\n")
		h.partial = lines[len(lines)-1]
		var profile *Profile
		for _, line := range lines[:len(lines)-1] {
			if p, ok := ParseProfile(line); ok {
				profile = &p
				continue
			}
			sample, ok := ParseSample(line)
			if !ok {
				continue
			}
			result := h.buildResult(sample, profile)
			profile = nil
			h.mu.Lock()
			h.lastResult = &result
			h.mu.Unlock()
			h.broadcast(EventResult, result)
		}
		if frame != nil && len(frame.JPEG) > 0 {
			h.broadcast(EventFrame, map[string]any{
				"frame":     base64.StdEncoding.EncodeToString(frame.JPEG),
				"width":     frame.Width,
				"height":    frame.Height,
				"frameTime": time.Now().Format("15:04:05.000"),
			})
		}
	}
}

// buildResult turns a telemetry sample into a result message.
func (h *Hub) buildResult(s Sample, profile *Profile) Result {
	res := Result{
		Source:      "k230",
		Engine:      "k230-kpu",
		Label:       s.Label,
		Unhealthy:   s.Unhealthy,
		Lesion:      s.Lesion,
		Fresh:       s.Fresh,
		Frame:       s.Frame,
		HealthRuns:  s.HealthRuns,
		SymptomRuns: s.SymptomRuns,
		ResultTime:  time.Now().Format("15:04:05.000"),
		Profile:     profile,
	}
	return res
}

// setState records a new connection state and notifies the clients.
func (h *Hub) setState(state, detail string) {
	h.mu.Lock()
	h.state = state
	h.detail = detail
	full := h.StateLocked()
	h.mu.Unlock()
	// The whole status is sent so the clients keep the port and the flags.
	h.broadcast(EventStatus, full)
}
