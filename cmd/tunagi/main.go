package main

import (
	"os"

	"github.com/sasaron/tunagi/cmd/compose"
)

func main() {
	os.Exit(compose.Main()) //nolint:forbidigo // main is where the process exits
}
