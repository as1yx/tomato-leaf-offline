package board

import (
	"testing"
	"time"
)

// slowPort answers every read only after a delay, so that the handshake of
// the hub can be watched while it is still running.
type slowPort struct {
	*fakePort
	delay time.Duration
}

// Read waits before the answer of the simulated board arrives.
func (p *slowPort) Read(buf []byte) (int, error) {
	time.Sleep(p.delay)
	return p.fakePort.Read(buf)
}

// TestHubHandshakeKeepsTheHubResponsive checks that the handshake with the
// board does not hold the lock of the hub. A blocked handshake froze every
// other board call, including the status of the whole application.
func TestHubHandshakeKeepsTheHubResponsive(t *testing.T) {
	board := newFakeBoard()
	port := &slowPort{fakePort: &fakePort{board: board}, delay: 300 * time.Millisecond}
	hub := NewHub()
	attached := make(chan error, 1)
	go func() {
		attached <- hub.attachPort(port, "COM3")
	}()

	// The hub has to answer while the handshake is still running.
	answered := make(chan Status, 1)
	go func() {
		answered <- hub.State()
	}()
	select {
	case <-answered:
	case <-time.After(2 * time.Second):
		t.Fatal("the hub blocked while the handshake was running")
	}

	if err := <-attached; err != nil {
		t.Fatalf("attach failed: %v", err)
	}
	if err := hub.Disconnect(); err != nil {
		t.Fatalf("disconnect failed: %v", err)
	}
}
