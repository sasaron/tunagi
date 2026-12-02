package compose_test

import (
	"context"
	"log"
	"os"

	"github.com/sasaron/tunagi/pkg/api"
	"github.com/sasaron/tunagi/pkg/compose"
)

func Example() {
	ctx := context.Background()
	svc := compose.NewComposeService(os.Stdout, os.Stderr)
	p, s, err := svc.Load(ctx, api.ProjectOptions{ProjectDir: "."})
	if err != nil {
		log.Fatal(err)
	}
	plan, err := svc.PlanUp(ctx, p, s, api.UpOptions{})
	if err != nil {
		log.Fatal(err)
	}
	log.Print(plan)
	if _, err := svc.Up(ctx, p, s, api.UpOptions{}); err != nil {
		log.Fatal(err)
	}
}
