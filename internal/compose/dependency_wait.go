package compose

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
)

const (
	defaultInterval      = 30 * time.Second
	defaultTimeout       = 30 * time.Second
	defaultRetries       = 3
	defaultStartInterval = 5 * time.Second
)

func healthCommand(test types.HealthCheckTest) ([]string, error) {
	if len(test) == 0 {
		return nil, fmt.Errorf("healthcheck has no test")
	}
	switch test[0] {
	case "CMD":
		return test[1:], nil
	case "CMD-SHELL":
		return []string{"/bin/sh", "-c", strings.Join(test[1:], " ")}, nil
	case "NONE":
		return nil, fmt.Errorf("healthcheck is disabled")
	}
	return []string{"/bin/sh", "-c", strings.Join(test, " ")}, nil
}

func duration(d *types.Duration, fallback time.Duration) time.Duration {
	if d == nil || *d == 0 {
		return fallback
	}
	return time.Duration(*d)
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

type healthSchedule struct {
	argv          []string
	interval      time.Duration
	timeout       time.Duration
	startPeriod   time.Duration
	startInterval time.Duration
	retries       uint64
}

func newHealthSchedule(hc *types.HealthCheckConfig) (healthSchedule, error) {
	argv, err := healthCommand(hc.Test)
	if err != nil {
		return healthSchedule{}, err
	}
	h := healthSchedule{
		argv:          argv,
		interval:      duration(hc.Interval, defaultInterval),
		timeout:       duration(hc.Timeout, defaultTimeout),
		startPeriod:   duration(hc.StartPeriod, 0),
		startInterval: duration(hc.StartInterval, defaultStartInterval),
		retries:       defaultRetries,
	}
	if hc.Retries != nil && *hc.Retries > 0 {
		h.retries = *hc.Retries
	}
	return h, nil
}

func (e Service) clock() (func(context.Context, time.Duration) error, func() time.Time) {
	wait, now := e.Sleep, e.Now
	if wait == nil {
		wait = sleep
	}
	if now == nil {
		now = time.Now
	}
	return wait, now
}

func (e Service) probe(ctx context.Context, name string, h healthSchedule) bool {
	ctx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()
	cmd := append(Command{"container", "exec", name}, h.argv...)
	return e.Client.Runner.Run(ctx, cmd, nil, io.Discard, io.Discard) == nil
}

func (e Service) waitHealthy(ctx context.Context, name string, hc *types.HealthCheckConfig) error {
	h, err := newHealthSchedule(hc)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	wait, now := e.clock()
	fmt.Fprintf(e.Err, "Container %s Waiting\n", name)
	start := now()
	var failures uint64
	for first := true; ; first = false {
		inStartPeriod := now().Sub(start) < h.startPeriod
		if !first {
			next := h.interval
			if inStartPeriod {
				next = h.startInterval
			}
			if err := wait(ctx, next); err != nil {
				return err
			}
		}
		if e.probe(ctx, name, h) {
			fmt.Fprintf(e.Err, "Container %s Healthy\n", name)
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !inStartPeriod {
			if failures++; failures >= h.retries {
				return fmt.Errorf("container %s is unhealthy: %d checks failed", name, failures)
			}
		}
	}
}
