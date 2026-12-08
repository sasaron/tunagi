package locker

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestLockWaitsAndHonorsCancel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "build.lock")
	unlock, err := Lock(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, lockErr := Lock(ctx, path); lockErr == nil {
		t.Fatal("second lock succeeded while the first is held")
	}
	unlock()
	again, err := Lock(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	again()
}
