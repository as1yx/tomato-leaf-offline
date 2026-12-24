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
	var out []Device
	for _, name := range ports {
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
		if vid == VendorID && pid == ProductID {
			out = append(out, Device{Port: name, VID: vid, PID: pid})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Port < out[j].Port })
	return out, nil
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
	return port, nil
}
