package api

import "io"

// ProjectOptions selects the compose files to load, like the global flags of
// the tunagi command.
type ProjectOptions struct {
	// Files are the compose files. When empty, compose.yaml and
	// compose.override.yaml are looked up from ProjectDir, and
	// compose.tunagi.yaml is added next to them.
	Files []string
	// ProjectName overrides the project name.
	ProjectName string
	// Profiles are the profiles to enable.
	Profiles []string
	// EnvFiles replace the default .env file.
	EnvFiles []string
	// ProjectDir is the working directory. The current directory when empty.
	ProjectDir string
	// TunagiFile is a helper file to merge when Files is given.
	TunagiFile string
	// Worktree gives each linked git worktree its own project, as
	// [worktree] enabled in tunagi.toml does.
	Worktree bool
	// Services limits the project to these services and their dependencies.
	Services []string
}

// UpOptions are the options of [Service.Up] and [Service.PlanUp].
type UpOptions struct {
	// Build builds images before starting containers.
	Build bool
	// RemoveOrphans removes containers of services not in the project.
	RemoveOrphans bool
}

// RunOptions are the options of [Service.Run].
type RunOptions struct {
	// Name is the container name. A <project>-<service>-run-<random> name is
	// used when empty.
	Name string
	// Command replaces the service's command.
	Command []string
	// ServicePort publishes the service's ports.
	ServicePort bool
	// Interactive attaches a TTY and stdin.
	Interactive bool
	// Remove removes the container when it exits.
	Remove bool
	// NoDeps skips starting the service's dependencies.
	NoDeps bool
}

// ExecOptions are the options of [Service.Exec].
type ExecOptions struct {
	// Index is the replica number, starting at 1. 1 when 0.
	Index   int
	TTY     bool
	Env     []string
	Workdir string
	User    string
	Command []string
}

// LogOptions are the options of [Service.Logs] and [Service.FollowLogs].
type LogOptions struct {
	Follow bool
	// Tail is the number of lines to show from the end. All lines when 0 or less.
	Tail int
}

// Streams are the standard streams of a command run in a container.
type Streams struct {
	In  io.Reader
	Out io.Writer
	Err io.Writer
}
