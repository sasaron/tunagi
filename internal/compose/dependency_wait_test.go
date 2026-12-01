package compose

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/internal/container"
)

type probeRunner struct {
	failFirst int
	calls     [][]string
}

func (p *probeRunner) Run(_ context.Context, args []string, _ io.Reader, _, _ io.Writer) error {
	p.calls = append(p.calls, args)
	if len(p.calls) <= p.failFirst {
		return errors.New("exit status 1")
	}
	return nil
}

func (p *probeRunner) Output(context.Context, []string) ([]byte, error) { return nil, nil }

func fakeClock() (func(context.Context, time.Duration) error, func() time.Time, *[]time.Duration) {
	now := time.Unix(0, 0)
	var waits []time.Duration
	sleep := func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		now = now.Add(d)
		return nil
	}
	return sleep, func() time.Time { return now }, &waits
}

func d(v time.Duration) *types.Duration { x := types.Duration(v); return &x }

func TestWaitHealthyIgnoresFailuresInStartPeriod(t *testing.T) {
	r := &probeRunner{failFirst: 4}
	sleep, now, waits := fakeClock()
	e := Service{Client: container.Client{Runner: r}, Err: io.Discard, Sleep: sleep, Now: now}
	retries := uint64(1)
	hc := &types.HealthCheckConfig{
		Test:          types.HealthCheckTest{"CMD-SHELL", "pg_isready", "-U", "app"},
		Interval:      d(10 * time.Second),
		StartPeriod:   d(20 * time.Second),
		StartInterval: d(5 * time.Second),
		Retries:       &retries,
	}
	if err := e.waitHealthy(context.Background(), "db-1", hc); err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{5 * time.Second, 5 * time.Second, 5 * time.Second, 5 * time.Second}
	if !slices.Equal(*waits, want) {
		t.Fatalf("waits = %v, want %v", *waits, want)
	}
	if got := strings.Join(r.calls[0], " "); got != "container exec db-1 /bin/sh -c pg_isready -U app" {
		t.Fatalf("probe = %s", got)
	}
}

func TestWaitHealthyGivesUpAfterRetries(t *testing.T) {
	r := &probeRunner{failFirst: 100}
	sleep, now, _ := fakeClock()
	e := Service{Client: container.Client{Runner: r}, Err: io.Discard, Sleep: sleep, Now: now}
	hc := &types.HealthCheckConfig{Test: types.HealthCheckTest{"CMD", "true"}, Interval: d(time.Second)}
	err := e.waitHealthy(context.Background(), "db-1", hc)
	if err == nil || !strings.Contains(err.Error(), "unhealthy") || len(r.calls) != defaultRetries {
		t.Fatalf("err = %v, calls = %d", err, len(r.calls))
	}
}

func TestWaitHealthyReturnsAtOnceWhenAlreadyHealthy(t *testing.T) {
	r := &probeRunner{}
	sleep, now, waits := fakeClock()
	e := Service{Client: container.Client{Runner: r}, Err: io.Discard, Sleep: sleep, Now: now}
	if err := e.waitHealthy(context.Background(), "db-1", &types.HealthCheckConfig{Test: types.HealthCheckTest{"CMD", "true"}}); err != nil {
		t.Fatal(err)
	}
	if len(*waits) != 0 {
		t.Fatalf("waited %v before the first check", *waits)
	}
}
