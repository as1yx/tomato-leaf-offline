package board

import "testing"

// TestParseIDs checks the identifiers of a Linux style port name.
func TestParseIDs(t *testing.T) {
	vid, pid := parseIDs("COM3 vid=1209 pid=abd1")
	if vid != VendorID || pid != ProductID {
		t.Fatalf("got %04x/%04x, want %04x/%04x", vid, pid, VendorID, ProductID)
	}
	if vid, pid := parseIDs("COM3"); vid != 0 || pid != 0 {
		t.Fatalf("a plain port name gave %04x/%04x", vid, pid)
	}
}

// TestBasePortName checks that the identifier suffix is dropped.
func TestBasePortName(t *testing.T) {
	if got := basePortName("COM3 vid=1209 pid=abd1"); got != "COM3" {
		t.Fatalf("got %q, want COM3", got)
	}
	if got := basePortName("COM3"); got != "COM3" {
		t.Fatalf("got %q, want COM3", got)
	}
}

// TestSelectBoardsUsesTheLookup checks that a board is found by the lookup
// when the port name carries no identifiers, which is the Windows case.
func TestSelectBoardsUsesTheLookup(t *testing.T) {
	lookup := func(port string) (int, int) {
		switch port {
		case "COM3":
			return VendorID, ProductID
		case "COM9":
			return 0x1A86, 0x7523
		}
		return 0, 0
	}
	devices := selectBoards([]string{"COM3", "COM9", "COM7"}, lookup)
	if len(devices) != 1 {
		t.Fatalf("got %d devices, want 1", len(devices))
	}
	if devices[0].Port != "COM3" {
		t.Fatalf("got the port %q, want COM3", devices[0].Port)
	}
	if devices[0].VID != VendorID || devices[0].PID != ProductID {
		t.Fatalf("got %04x/%04x, want %04x/%04x", devices[0].VID, devices[0].PID, VendorID, ProductID)
	}
}

// TestSelectBoardsUsesTheName checks that the identifiers of the port name
// are used when the platform reports them there.
func TestSelectBoardsUsesTheName(t *testing.T) {
	lookup := func(string) (int, int) { return 0, 0 }
	devices := selectBoards([]string{"COM5 vid=1209 pid=ABD1"}, lookup)
	if len(devices) != 1 {
		t.Fatalf("got %d devices, want 1", len(devices))
	}
	if devices[0].Port != "COM5" {
		t.Fatalf("got the port %q, want COM5", devices[0].Port)
	}
}
