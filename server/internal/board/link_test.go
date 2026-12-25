package board

import "testing"

// TestLinkQueriesTheVersionFirst checks that the handshake starts with the
// version query. The board only answers the descriptor query after it.
func TestLinkQueriesTheVersionFirst(t *testing.T) {
	board := newFakeBoard()
	port := &fakePort{board: board}
	link := NewLink(port)
	if err := link.VerifyDescriptor(); err != nil {
		t.Fatalf("the handshake failed: %v", err)
	}
	if len(port.written) < 2 {
		t.Fatalf("the handshake sent %d requests", len(port.written))
	}
	if port.written[0][1] != CmdVersion {
		t.Fatalf("the first request was %#x, want the version query", port.written[0][1])
	}
	if port.written[1][1] != CmdDescriptor {
		t.Fatalf("the second request was %#x, want the descriptor query", port.written[1][1])
	}
}
