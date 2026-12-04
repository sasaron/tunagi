package api

// Labels tunagi sets on the objects it creates. The com.docker.compose labels
// have the same meaning as in docker compose.
const (
	LabelProject     = "com.docker.compose.project"
	LabelService     = "com.docker.compose.service"
	LabelWorkingDir  = "com.docker.compose.project.working_dir"
	LabelConfigFiles = "com.docker.compose.project.config_files"
	LabelEnvFiles    = "com.docker.compose.project.environment_file"
	LabelOneoff      = "com.docker.compose.oneoff"
	LabelVolume      = "com.docker.compose.volume"
	LabelNetwork     = "com.docker.compose.network"
	LabelConfigHash  = "com.docker.compose.config-hash"
	LabelNumber      = "com.docker.compose.container-number"

	// LabelProxyTarget is the 127.0.0.1 address the *.localhost proxy forwards to.
	LabelProxyTarget = "dev.tunagi.proxy-target"
	// LabelNetworkHash is a hash of a network's internal flag and subnets.
	LabelNetworkHash = "dev.tunagi.network-hash"
	// LabelDockerAPIProject marks containers started through the Docker API that
	// tunagi serves to a service mounting docker.sock. down removes them.
	LabelDockerAPIProject = "dev.tunagi.docker-api.project"
)
