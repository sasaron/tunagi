package compose

import (
	"context"
)

func (e Service) StopServices(ctx context.Context, projectName string, services []string) error {
	containers, err := e.serviceContainers(ctx, projectName, services)
	if err != nil {
		return err
	}
	cmd := Command{"container", "stop"}
	for _, c := range containers {
		if c.Running() {
			e.status("Container %s Stopping\n", c.ID)
			cmd = append(cmd, c.ID)
		}
	}
	if len(cmd) == 2 {
		return nil
	}
	return e.run(ctx, cmd)
}
