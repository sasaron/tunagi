package compose

import (
	"context"
	"fmt"
)

func (e Service) StopServices(ctx context.Context, projectName string, services []string) error {
	containers, err := e.serviceContainers(ctx, projectName, services)
	if err != nil {
		return err
	}
	cmd := Command{"container", "stop"}
	for _, c := range containers {
		if c.Running() {
			fmt.Fprintf(e.Err, "Container %s Stopping\n", c.ID)
			cmd = append(cmd, c.ID)
		}
	}
	if len(cmd) == 2 {
		return nil
	}
	return e.run(ctx, cmd)
}
