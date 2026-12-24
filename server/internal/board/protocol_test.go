package board

import (
	"encoding/binary"
	"fmt"
	"sync"
	"testing"
	"time"
)

// fakePort is an in memory serial port that speaks the CanMV IDE protocol.
// It lets the protocol be tested without a board.
type fakePort struct {
	mu        sync.Mutex
	board     *fakeBoard
	pending   []byte
	reads     [][]byte
	written   [][]byte
	closed    bool
	readDelay time.Duration
}

// fakeBoard is the scripted behaviour of the simulated board.
type fakeBoard struct {
	descriptor []byte
	version    []byte
	status     byte
	frame      []byte
	frameSize  uint32
	width      uint32
	height     uint32
	stdout     string
	script     []byte
}

func newFakeBoard() *fakeBoard {
	descriptor := make([]byte, 64)
	copy(descriptor, []byte(ExpectedDescriptor))
	return &fakeBoard{
		descriptor: descriptor,
		version:    []byte("CanMV IDE 1.0\x00"),
		status:     ScriptRunning,
		width:      480,
		height:     640,
		frame:      []byte{0xff, 0xd8, 0xff, 0xd9},
		stdout:     "",
	}
}

// Write consumes a request. Commands with a payload are handled as soon
// as the whole request arrived.
func (p *fakePort) Write(data []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return 0, fmt.Errorf("port closed")
	}
	p.written = append(p.written, append([]byte{}, data...))
	p.pending = append(p.pending, data...)
	if len(p.pending) < 6 {
		return len(data), nil
	}
	command, length, err := ParseHeader(p.pending[:6])
	if err != nil {
		return len(data), nil
	}
	switch command {
	case CmdRunScript, CmdStopScript:
		if uint32(len(p.pending)-6) < length {
			return len(data), nil
		}
		payload := p.pending[6 : 6+int(length)]
		p.pending = nil
		p.answerSend(command, payload)
	}
	return len(data), nil
}

// answerSend handles the commands that carry a payload.
func (p *fakePort) answerSend(command byte, payload []byte) {
	switch command {
	case CmdRunScript:
		p.board.script = append([]byte{}, payload...)
		p.board.status = ScriptRunning
	case CmdStopScript:
		p.board.status = ScriptIdle
	}
}

// Read answers the last request.
func (p *fakePort) Read(buf []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return 0, fmt.Errorf("port closed")
	}
	if len(p.reads) == 0 {
		if len(p.pending) < 6 {
			return 0, fmt.Errorf("timeout")
		}
		command, length, err := ParseHeader(p.pending[:6])
		if err != nil {
			return 0, err
		}
		p.pending = nil
		p.reads = append(p.reads, p.answer(command, length))
	}
	if len(p.reads) == 0 {
		return 0, fmt.Errorf("timeout")
	}
	chunk := p.reads[0]
	n := copy(buf, chunk)
	if n == len(chunk) {
		p.reads = p.reads[1:]
	} else {
		p.reads[0] = chunk[n:]
	}
	return n, nil
}

// answer builds the response of one command.
func (p *fakePort) answer(command byte, length uint32) []byte {
	b := p.board
	switch command {
	case CmdVersion:
		return b.version
	case CmdDescriptor:
		return b.descriptor
	case CmdScriptStatus:
		buf := make([]byte, 4)
		buf[0] = b.status
		return buf
	case CmdFrameHeader:
		buf := make([]byte, 12)
		binary.LittleEndian.PutUint32(buf[0:], b.width)
		binary.LittleEndian.PutUint32(buf[4:], b.height)
		binary.LittleEndian.PutUint32(buf[8:], b.frameSize)
		return buf
	case CmdFrameData:
		return b.frame
	case CmdStdoutLength:
		buf := make([]byte, 4)
		binary.LittleEndian.PutUint32(buf, uint32(len(b.stdout)))
		return buf
	case CmdStdout:
		return []byte(b.stdout)
	}
	return nil
}

func (p *fakePort) SetReadTimeout(time.Duration) error { return nil }
func (p *fakePort) ResetInputBuffer() error            { return nil }
func (p *fakePort) Close() error                       { p.closed = true; return nil }

// TestBuildHeader checks the little endian request header.
func TestBuildHeader(t *testing.T) {
	header := BuildHeader(CmdFrameHeader, 12)
	if len(header) != 6 {
		t.Fatalf("header length %d", len(header))
	}
	if header[0] != 0x30 || header[1] != CmdFrameHeader {
		t.Fatalf("unexpected header % x", header)
	}
	if binary.LittleEndian.Uint32(header[2:]) != 12 {
		t.Fatalf("unexpected length field % x", header[2:])
	}
	command, length, err := ParseHeader(header)
	if err != nil || command != CmdFrameHeader || length != 12 {
		t.Fatalf("parse header failed: %v %d %d", err, command, length)
	}
}

// TestQueryReadsAnnouncedBytes verifies the request and the answer.
func TestQueryReadsAnnouncedBytes(t *testing.T) {
	port := &fakePort{board: newFakeBoard()}
	link := NewLink(port)
	descriptor, err := link.Descriptor()
	if err != nil {
		t.Fatalf("descriptor failed: %v", err)
	}
	if len(descriptor) != 64 {
		t.Fatalf("descriptor length %d", len(descriptor))
	}
	if !containsBytes(descriptor, []byte(ExpectedDescriptor)) {
		t.Fatal("descriptor does not name the board")
	}
	if len(port.written) != 1 || port.written[0][1] != CmdDescriptor || binary.LittleEndian.Uint32(port.written[0][2:]) != 64 {
		t.Fatalf("unexpected request % x", port.written)
	}
}

// TestVerifyDescriptorRejectsOtherBoards checks the hardware check.
func TestVerifyDescriptorRejectsOtherBoards(t *testing.T) {
	board := newFakeBoard()
	board.descriptor = make([]byte, 64)
	copy(board.descriptor, []byte("some other board"))
	link := NewLink(&fakePort{board: board})
	if err := link.VerifyDescriptor(); err == nil {
		t.Fatal("the wrong board must be rejected")
	}
}

// TestScriptState checks the four byte script state.
func TestScriptState(t *testing.T) {
	board := newFakeBoard()
	link := NewLink(&fakePort{board: board})
	state, err := link.ScriptState()
	if err != nil {
		t.Fatal(err)
	}
	if state != ScriptRunning {
		t.Fatalf("state %d", state)
	}
}

// TestReadFrame reads the header and the JPEG body.
func TestReadFrame(t *testing.T) {
	board := newFakeBoard()
	board.frameSize = uint32(len(board.frame))
	link := NewLink(&fakePort{board: board})
	frame, err := link.ReadFrame()
	if err != nil {
		t.Fatal(err)
	}
	if frame == nil || len(frame.JPEG) != len(board.frame) {
		t.Fatalf("unexpected frame %v", frame)
	}
	if frame.Width != 480 || frame.Height != 640 {
		t.Fatalf("unexpected size %dx%d", frame.Width, frame.Height)
	}
}

// TestReadFrameRejectsOversizedFrames checks the size limits.
func TestReadFrameRejectsOversizedFrames(t *testing.T) {
	board := newFakeBoard()
	board.frameSize = MaxFrameBytes + 1
	link := NewLink(&fakePort{board: board})
	if _, err := link.ReadFrame(); err == nil {
		t.Fatal("an oversized frame must be rejected")
	}
}

// TestOutputReadsStdout checks the stdout length and body.
func TestOutputReadsStdout(t *testing.T) {
	board := newFakeBoard()
	board.stdout = "SAMPLE 1 20 3 1 healthy 1 12345 ok 0.01 None\n"
	link := NewLink(&fakePort{board: board})
	text, err := link.Output()
	if err != nil {
		t.Fatal(err)
	}
	if text != board.stdout {
		t.Fatalf("unexpected stdout %q", text)
	}
}

// TestParseSample reads the telemetry line of the board.
func TestParseSample(t *testing.T) {
	line := "SAMPLE 7 42 11 4 wilt 1 98765 direct 0.9312 0.0395"
	sample, ok := ParseSample(line)
	if !ok {
		t.Fatal("the sample line must parse")
	}
	if sample.Frame != 7 || sample.IntervalMs != 42 || sample.HealthRuns != 11 || sample.SymptomRuns != 4 {
		t.Fatalf("unexpected counters %+v", sample)
	}
	if sample.Label != "wilt" || !sample.Fresh || sample.Framing != "direct" {
		t.Fatalf("unexpected state %+v", sample)
	}
	if sample.HeapFree == nil || *sample.HeapFree != 98765 {
		t.Fatalf("unexpected heap %v", sample.HeapFree)
	}
	if sample.Unhealthy == nil || *sample.Unhealthy != 0.9312 {
		t.Fatalf("unexpected score %v", sample.Unhealthy)
	}
	if sample.Lesion == nil || *sample.Lesion != 0.0395 {
		t.Fatalf("unexpected lesion %v", sample.Lesion)
	}
}

// TestParseSampleNoneAndErrors checks the None values and broken lines.
func TestParseSampleNoneAndErrors(t *testing.T) {
	sample, ok := ParseSample("SAMPLE 1 20 0 0 healthy 0 None ok 0.02 None")
	if !ok {
		t.Fatal("the sample line must parse")
	}
	if sample.HeapFree != nil || sample.Lesion != nil {
		t.Fatalf("None must parse as null: %+v", sample)
	}
	if sample.Fresh {
		t.Fatal("fresh must be false")
	}
	for _, broken := range []string{
		"SAMPLE 1 20 0 0 healthy",
		"SAMPLE x 20 0 0 healthy 0 None ok 0.02 None",
		"PROFILE_MS 1 2 3 4 5",
		"random output",
	} {
		if _, ok := ParseSample(broken); ok {
			t.Fatalf("the broken line %q must not parse", broken)
		}
	}
}

// TestParseProfile reads the timing line of the board.
func TestParseProfile(t *testing.T) {
	profile, ok := ParseProfile("PROFILE_MS 3 11 12 13 14")
	if !ok {
		t.Fatal("the profile line must parse")
	}
	if profile.PrepareMs != 3 || profile.HealthLoadMs != 11 || profile.HealthScoreMs != 12 {
		t.Fatalf("unexpected profile %+v", profile)
	}
	if profile.SymptomLoadMs != 13 || profile.SymptomScoreMs != 14 {
		t.Fatalf("unexpected profile %+v", profile)
	}
	if _, ok := ParseProfile("PROFILE_MS 3 11"); ok {
		t.Fatal("a short profile line must not parse")
	}
}

// TestRunScriptSendsFixedPayload checks that the script is sent with 0x05.
func TestRunScriptSendsFixedPayload(t *testing.T) {
	board := newFakeBoard()
	board.status = ScriptIdle
	port := &fakePort{board: board}
	link := NewLink(port)
	if err := link.RunScript([]byte("print('x')\n")); err != nil {
		t.Fatal(err)
	}
	if board.status != ScriptRunning {
		t.Fatal("the board must run after 0x05")
	}
	if len(port.written) == 0 || port.written[0][1] != CmdRunScript {
		t.Fatalf("unexpected request % x", port.written)
	}
}
