package compose

import (
	"context"
	"errors"
	"fmt"
)

func (e Service) StartServices(ctx context.Context, projectName string, services []string) error {
	containers, err := e.serviceContainers(ctx, projectName, services)
	if err != nil {
		return err
	}
	if len(containers) == 0 {
		return errors.New("no containers to start; run up first")
	}
	for _, c := range containers {
		if c.Running() {
			continue
		}
		fmt.Fprintf(e.Err, "Container %s Starting\n", c.ID)
		if err := e.run(ctx, Command{"container", "start", c.ID}); err != nil {
			return err
		}
	}
	return nil
}
