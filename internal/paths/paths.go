// Package paths gives the data and config paths.
package paths

import (
	"os"
	"path/filepath"
)

func UserConfig() (string, error) {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "tunagi", "config.toml"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "tunagi", "config.toml"), nil
}

func DataDir() (string, error) {
	if dir := os.Getenv("XDG_DATA_HOME"); dir != "" {
		return filepath.Join(dir, "tunagi"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "tunagi"), nil
}

func SharedVolume(dataDir, name string) string {
	return filepath.Join(dataDir, "volumes", name)
}

func SharedVolumes(dataDir string) string {
	return filepath.Join(dataDir, "volumes")
}

func Project(dataDir, project string) string {
	return filepath.Join(dataDir, "projects", project)
}

func ProjectObject(dataDir, project, kind, name string) string {
	return filepath.Join(Project(dataDir, project), kind, name)
}

func BuildLock(dataDir string) string {
	return filepath.Join(dataDir, "build.lock")
}

// DockerSocket is where the project's Docker API listens, for services mounting docker.sock.
func DockerSocket(dataDir, project string) string {
	return filepath.Join(Project(dataDir, project), "docker.sock")
}

// DockerStaging holds files put into the Docker API's containers before they start.
func DockerStaging(dataDir, project string) string {
	return filepath.Join(Project(dataDir, project), "docker-staging")
}

// ContainerPlugin is the plugin directory tunagi links into Apple container's plugin directory.
func ContainerPlugin(dataDir, name string) string {
	return filepath.Join(dataDir, "container-plugin", name)
}
