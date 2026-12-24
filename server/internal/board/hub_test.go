package board

import (
	"encoding/json"
	"testing"
	"time"
)

// waitForEvent reads events until the wanted name arrives or the timeout
// expires.
func waitForEvent(t *testing.T, events chan Event, name string) Event {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				t.Fatalf("the event channel was closed while waiting for %q", name)
			}
			if ev.Name == name {
				return ev
			}
		case <-deadline:
			t.Fatalf("the event %q did not arrive", name)
		}
	}
}

// TestHubStreamsResultsAndStatus drives the hub with the simulated board and
// checks the events that the server turns into server sent events.
func TestHubStreamsResultsAndStatus(t *testing.T) {
	board := newFakeBoard()
	board.stdout = "SAMPLE 1 20 3 1 wilt 1 12345 direct 0.9312 0.0395\n"
	port := &fakePort{board: board}
	hub := NewHub()
	if err := hub.attachPort(port, "COM3"); err != nil {
		t.Fatalf("attach failed: %v", err)
	}
	events, cancel := hub.Subscribe()
	defer cancel()

	resultEvent := waitForEvent(t, events, EventResult)
	var result Result
	if err := json.Unmarshal(resultEvent.Data, &result); err != nil {
		t.Fatalf("the result event is not valid JSON: %v", err)
	}
	if result.Label != "wilt" || result.Source != "k230" || result.Engine != "k230-kpu" {
		t.Fatalf("unexpected result %+v", result)
	}
	if result.Unhealthy == nil || *result.Unhealthy != 0.9312 {
		t.Fatalf("unexpected score %v", result.Unhealthy)
	}
	if result.Lesion == nil || *result.Lesion != 0.0395 {
		t.Fatalf("unexpected lesion score %v", result.Lesion)
	}
	if !result.Fresh || result.HealthRuns != 3 || result.SymptomRuns != 1 {
		t.Fatalf("unexpected counters %+v", result)
	}

	// A board that runs its own program must be reported as such.
	state := hub.State()
	if state.State != "connected" || state.StartedBy || !state.BoardImage {
		t.Fatalf("unexpected state %+v", state)
	}

	if err := hub.Disconnect(); err != nil {
		t.Fatalf("disconnect failed: %v", err)
	}
	// The subscribers have to learn that the board is gone.
	statusEvent := waitForEvent(t, events, EventStatus)
	var status Status
	if err := json.Unmarshal(statusEvent.Data, &status); err != nil {
		t.Fatalf("the status event is not valid JSON: %v", err)
	}
	if status.State != "idle" {
		t.Fatalf("unexpected status %+v", status)
	}
	if status.BoardImage {
		t.Fatalf("a disconnected board must not report a board image: %+v", status)
	}
}

// TestHubStartedScriptIsNotABoardImage checks the flag of a board whose
// script was started by this application.
func TestHubStartedScriptIsNotABoardImage(t *testing.T) {
	board := newFakeBoard()
	board.status = ScriptIdle
	port := &fakePort{board: board}
	hub := NewHub()
	if err := hub.startPort(port, "COM3", []byte("# packaged script\n")); err != nil {
		t.Fatalf("start failed: %v", err)
	}
	state := hub.State()
	if state.State != "connected" || !state.StartedBy || state.BoardImage {
		t.Fatalf("unexpected state %+v", state)
	}
	if len(port.written) == 0 {
		t.Fatal("the script was not sent")
	}
	if err := hub.Disconnect(); err != nil {
		t.Fatalf("disconnect failed: %v", err)
	}
}

// TestHubStartRefusesBusyBoard checks that the start command is not sent
// to a board that already runs a program. The board is only mirrored
// read-only in that case, it is never interrupted.
func TestHubStartRefusesBusyBoard(t *testing.T) {
	board := newFakeBoard()
	board.status = ScriptRunning
	port := &fakePort{board: board}
	hub := NewHub()
	if err := hub.startPort(port, "COM3", []byte("# packaged script\n")); err == nil {
		t.Fatal("a busy board must not be restarted")
	}
	if hub.Connected() {
		t.Fatal("the hub must stay disconnected")
	}
	for _, request := range port.written {
		if len(request) > 1 && request[1] == CmdRunScript {
			t.Fatal("the start command must not reach a busy board")
		}
	}
	// The read-only attach of the same board is allowed.
	other := NewHub()
	if err := other.attachPort(&fakePort{board: board}, "COM3"); err != nil {
		t.Fatalf("the read-only attach must work: %v", err)
	}
	state := other.State()
	if !state.BoardImage || state.StartedBy {
		t.Fatalf("unexpected state %+v", state)
	}
	_ = other.Disconnect()
}
