package compose

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/compose-spec/compose-go/v2/types"
)

func (e Service) Pull(ctx context.Context, p *types.Project, services []string) error {
	seen := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(p.Services)) {
		svc := p.Services[name]
		if len(services) > 0 && !slices.Contains(services, name) || svc.Image == "" || svc.Build != nil || seen[svc.Image] {
			continue
		}
		seen[svc.Image] = true
		fmt.Fprintf(e.Err, "Pulling %s\n", svc.Image)
		if err := e.Client.Runner.Run(ctx, Command{"container", "image", "pull", "--progress", "none", svc.Image}, nil, io.Discard, e.Err); err != nil {
			return fmt.Errorf("pull %s: %w", svc.Image, err)
		}
	}
	return nil
}
