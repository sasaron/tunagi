package compose

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sasaron/tunagi/internal/dockerapi"
)

func TestSecondDockerAPIKeepsTheFirst(t *testing.T) {
	dir, err := os.MkdirTemp("", "da")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, "d.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go serveDockerAPI(ctx, socket, dockerapi.Config{Project: "p"})
	deadline := time.Now().Add(5 * time.Second)
	for !dockerapi.Serving(socket) {
		if time.Now().After(deadline) {
			t.Fatal("the first API did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := serveDockerAPI(ctx, socket, dockerapi.Config{Project: "p"}); err == nil {
		t.Fatal("a second API started on the same socket")
	}
	if !dockerapi.Serving(socket) {
		t.Fatal("the first API lost its socket")
	}
}
