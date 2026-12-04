package compose

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/sasaron/tunagi/internal/dockerapi"
	"github.com/sasaron/tunagi/internal/loader"
	"github.com/sasaron/tunagi/internal/paths"
)

// macOS limits a unix socket path to 104 bytes, including the terminating NUL.
const maxSocketPath = 103

func dockerAPICommand(g *globalFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "docker-api",
		Short: "Serve the Docker API to services that mount docker.sock (experimental)",
		Long: "Serve the part of the Docker Engine API that a service mounting /var/run/docker.sock needs\n" +
			"to start containers of its own. The API sees only this project's containers and networks.\n" +
			"Keep it running while the project is up.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, s, err := loader.Resolve(cmd.Context(), g.request(nil))
			if err != nil {
				return err
			}
			socket := paths.DockerSocket(s.DataDir, p.Name)
			return serveDockerAPI(cmd.Context(), socket, dockerapi.Config{
				Project:    p.Name,
				Domain:     s.Domain,
				StagingDir: paths.DockerStaging(s.DataDir, p.Name),
			})
		},
	}
}

func serveDockerAPI(ctx context.Context, socket string, c dockerapi.Config) error {
	if len(socket) > maxSocketPath {
		return fmt.Errorf("socket path %s is longer than macOS allows (%d bytes)", socket, maxSocketPath)
	}
	if err := os.MkdirAll(filepath.Dir(socket), 0o700); err != nil {
		return err
	}
	if dockerapi.Serving(socket) {
		return fmt.Errorf("the Docker API of project %s is already served on %s", c.Project, socket)
	}
	if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	l, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	if err := os.Chmod(socket, 0o600); err != nil {
		l.Close()
		return err
	}
	srv := &http.Server{Handler: dockerapi.New(c)}
	go func() {
		<-ctx.Done()
		srv.Close()
	}()
	log.Printf("serving the Docker API for project %s on %s", c.Project, socket)
	if err := srv.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
