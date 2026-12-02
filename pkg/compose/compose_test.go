package compose

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/compose-spec/compose-go/v2/types"

	"github.com/sasaron/tunagi/pkg/api"
)

func TestRejectsSettingsNotFromLoad(t *testing.T) {
	svc := NewComposeService(io.Discard, io.Discard)
	ctx := context.Background()
	p := &types.Project{Name: "p"}
	calls := map[string]func(api.Settings) error{
		"Down": func(s api.Settings) error { return svc.Down(ctx, "p", s, true) },
		"Up": func(s api.Settings) error {
			_, err := svc.Up(ctx, p, s, api.UpOptions{})
			return err
		},
		"PlanUp": func(s api.Settings) error {
			_, err := svc.PlanUp(ctx, p, s, api.UpOptions{})
			return err
		},
		"Run": func(s api.Settings) error {
			_, err := svc.Run(ctx, p, s, "web", api.RunOptions{}, api.Streams{})
			return err
		},
	}
	for name, call := range calls {
		err := call(api.Settings{Domain: "t.internal"})
		if err == nil || !strings.Contains(err.Error(), "DataDir is empty") {
			t.Errorf("%s with empty DataDir: got %v", name, err)
		}
	}
}
