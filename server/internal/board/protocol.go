// Package board implements the CanMV IDE USB protocol of the K230D board.
//
// The protocol is documented in HANDOFF.md and in reference/pc/board_link.py:
// every request starts with the little endian header <BBI (0x30, command,
// length). A query announces the number of bytes it expects, a send
// announces the length of its payload.
package board

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
)

// Command bytes of the CanMV IDE USB protocol.
const (
	CmdVersion       byte = 0x80
	CmdFrameHeader   byte = 0x81
	CmdFrameData     byte = 0x82
	CmdDescriptor    byte = 0x83
	CmdScriptStatus  byte = 0x87
	CmdStdoutLength  byte = 0x8E
	CmdStdout        byte = 0x8F
	CmdRunScript     byte = 0x05
	CmdStopScript    byte = 0x06
	CmdUploadFile    byte = 0x20
	CmdUploadChunk   byte = 0x21
	CmdFileStatus    byte = 0xA0
	CmdFileStatusFin byte = 0xA1
)

// HeaderByte is the first byte of every request.
const HeaderByte byte = 0x30

// ExpectedDescriptor must be part of the 64 byte descriptor of the board.
const ExpectedDescriptor = "CanMV K230D ATK-DNK230D"

// USB identifiers of the board.
const (
	VendorID  = 0x1209
	ProductID = 0xABD1
)

// BaudRate is the serial speed of the CanMV IDE USB protocol.
const BaudRate = 12000000

// Limits of the protocol.
const (
	MaxFrameBytes  = 2 * 1024 * 1024
	MaxStdoutSize  = 65536
	MaxFramePixels = 1280 * 960
)

// BuildHeader returns the six byte request header.
func BuildHeader(command byte, length uint32) []byte {
	buf := make([]byte, 6)
	buf[0] = HeaderByte
	buf[1] = command
	binary.LittleEndian.PutUint32(buf[2:], length)
	return buf
}

// ParseHeader validates a request header and returns the command and the
// announced length.
func ParseHeader(buf []byte) (byte, uint32, error) {
	if len(buf) < 6 {
		return 0, 0, fmt.Errorf("short protocol header")
	}
	if buf[0] != HeaderByte {
		return 0, 0, fmt.Errorf("unexpected protocol header %#x", buf[0])
	}
	return buf[1], binary.LittleEndian.Uint32(buf[2:6]), nil
}

// Script states of the board.
const (
	ScriptIdle    byte = 0
	ScriptRunning byte = 1
)

// FrameHeader describes one LCD frame offered by the board.
type FrameHeader struct {
	Width  uint32
	Height uint32
	Size   uint32
}

// Valid reports whether the frame header is acceptable.
func (h FrameHeader) Valid() bool {
	if h.Size == 0 {
		return false
	}
	if h.Size > MaxFrameBytes {
		return false
	}
	if h.Width == 0 || h.Height == 0 {
		return false
	}
	return h.Width*h.Height <= MaxFramePixels
}

// Sample is one telemetry line printed by the board script.
type Sample struct {
	Frame       int
	IntervalMs  int
	HealthRuns  int
	SymptomRuns int
	Label       string
	Fresh       bool
	HeapFree    *int64
	Framing     string
	Unhealthy   *float64
	Lesion      *float64
}

// ParseSample reads a SAMPLE line of the board output.
//
//	SAMPLE frame interval_ms health_runs symptom_runs label fresh heap framing p q
func ParseSample(line string) (Sample, bool) {
	fields := strings.Fields(strings.TrimSpace(line))
	if len(fields) != 11 || fields[0] != "SAMPLE" {
		return Sample{}, false
	}
	var s Sample
	frame, err := strconv.Atoi(fields[1])
	if err != nil {
		return Sample{}, false
	}
	s.Frame = frame
	if s.IntervalMs, err = strconv.Atoi(fields[2]); err != nil {
		return Sample{}, false
	}
	if s.HealthRuns, err = strconv.Atoi(fields[3]); err != nil {
		return Sample{}, false
	}
	if s.SymptomRuns, err = strconv.Atoi(fields[4]); err != nil {
		return Sample{}, false
	}
	s.Label = fields[5]
	fresh, err := strconv.Atoi(fields[6])
	if err != nil {
		return Sample{}, false
	}
	s.Fresh = fresh == 1
	heap, ok := parseInt(fields[7])
	if !ok {
		return Sample{}, false
	}
	s.HeapFree = heap
	s.Framing = fields[8]
	unhealthy, ok := parseFloat(fields[9])
	if !ok {
		return Sample{}, false
	}
	s.Unhealthy = unhealthy
	lesion, ok := parseFloat(fields[10])
	if !ok {
		return Sample{}, false
	}
	s.Lesion = lesion
	return s, true
}

// Profile holds the five timing values of a PROFILE_MS line.
type Profile struct {
	PrepareMs      int
	HealthLoadMs   int
	HealthScoreMs  int
	SymptomLoadMs  int
	SymptomScoreMs int
}

// ParseProfile reads a PROFILE_MS line of the board output.
func ParseProfile(line string) (Profile, bool) {
	fields := strings.Fields(strings.TrimSpace(line))
	if len(fields) != 6 || fields[0] != "PROFILE_MS" {
		return Profile{}, false
	}
	values := make([]int, 5)
	for i := 0; i < 5; i++ {
		v, err := strconv.Atoi(fields[i+1])
		if err != nil {
			return Profile{}, false
		}
		values[i] = v
	}
	return Profile{
		PrepareMs:      values[0],
		HealthLoadMs:   values[1],
		HealthScoreMs:  values[2],
		SymptomLoadMs:  values[3],
		SymptomScoreMs: values[4],
	}, true
}

// parseInt reads an integer. The literal None is a valid value and becomes
// a null pointer.
func parseInt(field string) (*int64, bool) {
	if field == "None" {
		return nil, true
	}
	v, err := strconv.ParseInt(field, 10, 64)
	if err != nil {
		return nil, false
	}
	return &v, true
}

// parseFloat reads a float. The literal None is a valid value and becomes a
// null pointer.
func parseFloat(field string) (*float64, bool) {
	if field == "None" {
		return nil, true
	}
	v, err := strconv.ParseFloat(field, 64)
	if err != nil {
		return nil, false
	}
	return &v, true
}
