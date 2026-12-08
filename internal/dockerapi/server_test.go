package dockerapi

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestServingAnswersUnderCanceledContext(t *testing.T) {
	// t.TempDir is too long for a unix socket path on macOS.
	dir, err := os.MkdirTemp("", "da")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "d.sock")
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if !Serving(ctx, socket) {
		t.Fatal("Serving() = false for a listening socket under a canceled context")
	}
}
