package board

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"go.bug.st/serial"
)

// Port is the subset of a serial port that the protocol needs. The tests
// replace it with an in memory implementation.
type Port interface {
	Write(p []byte) (int, error)
	Read(p []byte) (int, error)
	SetReadTimeout(d time.Duration) error
	ResetInputBuffer() error
	Close() error
}

// Device describes one detected board.
type Device struct {
	Port string
	VID  int
	PID  int
}

// ListDevices returns the ports that belong to a CanMV K230D board.
func ListDevices() ([]Device, error) {
	ports, err := serial.GetPortsList()
	if err != nil {
		return nil, err
	}
	return selectBoards(ports, usbIDLookup()), nil
}

// selectBoards keeps the ports whose USB identifiers are the ones of the
// board. The identifiers are read from the port name when the platform
// reports them there, otherwise they are looked up. The lookup matters on
// Windows, where the port name is the plain name and carries no USB
// identifiers at all.
func selectBoards(ports []string, lookup func(string) (int, int)) []Device {
	var out []Device
	for _, name := range ports {
		vid, pid := parseIDs(name)
		if vid == 0 || pid == 0 {
			vid, pid = lookup(name)
		}
		if vid != VendorID || pid != ProductID {
			continue
		}
		out = append(out, Device{Port: basePortName(name), VID: vid, PID: pid})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Port < out[j].Port })
	return out
}

// parseIDs reads the identifiers from a port name in the style that Linux
// uses, for example "COM3 vid=1209 pid=abd1".
func parseIDs(name string) (int, int) {
	vid, pid := 0, 0
	for _, item := range strings.Split(name, " ") {
		parts := strings.Split(item, "=")
		if len(parts) != 2 {
			continue
		}
		switch strings.ToLower(parts[0]) {
		case "vid":
			fmt.Sscanf(parts[1], "%04x", &vid)
		case "pid":
			fmt.Sscanf(parts[1], "%04x", &pid)
		}
	}
	return vid, pid
}

// basePortName drops the identifier suffix from a port name, because the
// name has to stay usable for opening the port.
func basePortName(name string) string {
	if index := strings.Index(name, " vid="); index > 0 {
		return name[:index]
	}
	return name
}

// OpenPort opens a serial port with the speed of the CanMV IDE protocol.
func OpenPort(name string) (Port, error) {
	mode := &serial.Mode{
		BaudRate: BaudRate,
		DataBits: 8,
		Parity:   serial.NoParity,
		StopBits: serial.OneStopBit,
	}
	port, err := serial.Open(name, mode)
	if err != nil {
		return nil, err
	}
	port.SetReadTimeout(time.Second)
	// The board needs a moment to bring up its USB service after the port
	// was opened, and it may have sent a banner that has to be dropped
	// before the first command.
	time.Sleep(SettleDelay)
	port.ResetInputBuffer()
	return port, nil
}
