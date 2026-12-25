package board

import (
	"errors"
	"fmt"
	"time"
)

// ErrNoDevice is returned when no board is connected.
var ErrNoDevice = errors.New("no K230D board is connected")

// Link talks to the board over one serial port. A single worker owns the
// port, so every method has to be called from the same goroutine.
type Link struct {
	port    Port
	readTO  time.Duration
	writeTO time.Duration
	retries int
	lastRaw []byte
}

// SettleDelay is the time the board needs after the port was opened
// before it answers the first command.
const SettleDelay = 400 * time.Millisecond

// NewLink wraps a serial port.
func NewLink(port Port) *Link {
	return &Link{port: port, readTO: time.Second, writeTO: 8 * time.Second}
}

// Close releases the port.
func (l *Link) Close() error {
	if l.port == nil {
		return nil
	}
	return l.port.Close()
}

// PortName returns the name of the underlying port when it is known.
func (l *Link) PortName() string {
	if p, ok := l.port.(interface{ Name() string }); ok {
		return p.Name()
	}
	return ""
}

// Query sends a request and reads the announced number of bytes.
func (l *Link) Query(command byte, size uint32) ([]byte, error) {
	if _, err := l.port.Write(BuildHeader(command, size)); err != nil {
		return nil, err
	}
	if size == 0 {
		return nil, nil
	}
	buf := make([]byte, size)
	read, err := readFull(l.port, buf, l.readTO)
	if err != nil {
		return nil, fmt.Errorf("query %#x failed after %d of %d bytes: %w", command, read, size, err)
	}
	return buf, nil
}

// Send transmits a payload with the given command.
func (l *Link) Send(command byte, payload []byte) error {
	header := BuildHeader(command, uint32(len(payload)))
	if _, err := l.port.Write(header); err != nil {
		return err
	}
	if len(payload) == 0 {
		return nil
	}
	time.Sleep(10 * time.Millisecond)
	_, err := l.port.Write(payload)
	return err
}

// Version reads the twelve byte IDE version string.
func (l *Link) Version() ([]byte, error) {
	return l.Query(CmdVersion, 12)
}

// Descriptor reads the sixty four byte hardware descriptor.
func (l *Link) Descriptor() ([]byte, error) {
	return l.Query(CmdDescriptor, 64)
}

// VerifyDescriptor checks that the descriptor belongs to the expected board.
// The board answers the descriptor query only after the version query, in
// the same order as the reference implementation uses.
func (l *Link) VerifyDescriptor() error {
	version, err := l.Version()
	if err != nil {
		return err
	}
	if len(version) != 12 {
		return fmt.Errorf("no CanMV IDE version response")
	}
	data, err := l.Descriptor()
	if err != nil {
		return err
	}
	if !containsBytes(data, []byte(ExpectedDescriptor)) {
		return fmt.Errorf("unexpected hardware descriptor: %q", string(data))
	}
	return nil
}

// ScriptState reads the four byte script state. Zero means idle, one means
// that a script is running.
func (l *Link) ScriptState() (byte, error) {
	data, err := l.Query(CmdScriptStatus, 4)
	if err != nil {
		return 0, err
	}
	if len(data) < 4 {
		return 0, fmt.Errorf("incomplete script status")
	}
	return data[0], nil
}

// RunScript sends the fixed RAM script to an idle board.
func (l *Link) RunScript(source []byte) error {
	if len(source) == 0 {
		return errors.New("the board script is empty")
	}
	if len(source)%64 == 0 {
		source = append(append([]byte{}, source...), byte(10))
	}
	return l.Send(CmdRunScript, source)
}

// StopScript asks the board to stop the running script.
func (l *Link) StopScript() error {
	return l.Send(CmdStopScript, nil)
}

// Output reads the standard output of the board.
func (l *Link) Output() (string, error) {
	data, err := l.Query(CmdStdoutLength, 4)
	if err != nil {
		return "", err
	}
	if len(data) < 4 {
		return "", fmt.Errorf("incomplete stdout length")
	}
	size := uint32(data[0]) | uint32(data[1])<<8 | uint32(data[2])<<16 | uint32(data[3])<<24
	if size > MaxStdoutSize {
		return "", fmt.Errorf("invalid stdout length %d", size)
	}
	if size == 0 {
		return "", nil
	}
	body, err := l.Query(CmdStdout, size)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

// Frame is one JPEG frame of the LCD mirror.
type Frame struct {
	JPEG   []byte
	Width  uint32
	Height uint32
}

// ReadFrame reads one frame of the LCD mirror. A board that has nothing to
// show returns an empty frame without an error.
func (l *Link) ReadFrame() (*Frame, error) {
	header, err := l.Query(CmdFrameHeader, 12)
	if err != nil {
		return nil, err
	}
	if len(header) < 12 {
		return nil, fmt.Errorf("incomplete frame header")
	}
	fh := FrameHeader{
		Width:  le32(header[0:4]),
		Height: le32(header[4:8]),
		Size:   le32(header[8:12]),
	}
	if fh.Size == 0 {
		return nil, nil
	}
	if !fh.Valid() {
		return nil, fmt.Errorf("unexpected frame size %dx%d (%d bytes)", fh.Width, fh.Height, fh.Size)
	}
	body, err := l.Query(CmdFrameData, fh.Size)
	if err != nil {
		return nil, err
	}
	return &Frame{JPEG: body, Width: fh.Width, Height: fh.Height}, nil
}

// ResetInput drops buffered bytes of the board.
func (l *Link) ResetInput() error {
	return l.port.ResetInputBuffer()
}

// le32 reads a little endian uint32.
func le32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

// readFull reads exactly len(buf) bytes.
func readFull(port Port, buf []byte, timeout time.Duration) (int, error) {
	total := 0
	for total < len(buf) {
		if err := port.SetReadTimeout(timeout); err != nil {
			return total, err
		}
		n, err := port.Read(buf[total:])
		if n > 0 {
			total += n
		}
		if err != nil {
			return total, err
		}
		if n == 0 {
			return total, fmt.Errorf("timeout")
		}
	}
	return total, nil
}

// containsBytes reports whether needle occurs in haystack.
func containsBytes(haystack, needle []byte) bool {
	if len(needle) == 0 || len(needle) > len(haystack) {
		return false
	}
outer:
	for i := 0; i+len(needle) <= len(haystack); i++ {
		for j := range needle {
			if haystack[i+j] != needle[j] {
				continue outer
			}
		}
		return true
	}
	return false
}
