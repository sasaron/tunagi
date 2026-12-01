package api

import "io"

type UpOptions struct {
	Build         bool
	RemoveOrphans bool
}

type RunOptions struct {
	Name        string
	Command     []string
	ServicePort bool
	Interactive bool
	Remove      bool
	NoDeps      bool
}

type ExecOptions struct {
	Index   int
	TTY     bool
	Env     []string
	Workdir string
	User    string
	Command []string
}

type LogOptions struct {
	Follow bool
	Tail   int
}

type Streams struct {
	In  io.Reader
	Out io.Writer
	Err io.Writer
}
