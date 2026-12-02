package api

// Settings are the machine and repository settings an operation needs. They
// come from ~/.config/tunagi/config.toml and the repository's tunagi.toml;
// [Service.Load] returns them with the project.
type Settings struct {
	// Domain is the parent DNS domain, tunagi.internal by default.
	Domain string
	// Memory is the default memory of each container, such as "2g".
	// Apple container's default when empty.
	Memory string
	// CPUs is the default number of CPUs of each container.
	// Apple container's default when 0.
	CPUs int
	// DataDir holds files written for configs and secrets, and the host
	// directories of volumes shared by several containers. Required.
	DataDir string
	// NoPublish skips publishing ports, as in a secondary git worktree.
	NoPublish bool
}
