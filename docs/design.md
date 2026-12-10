# Design

Primary sources:

- apple/container 1.7.1 docs (technical-overview.md, command-reference.md, networking.md, volumes.md, host-integration.md, runtime-configuration.md, container-system-config.md, architecture/dns.md), the README, and the 1.6.0 and 1.7.1 release notes
- `container` 1.7.1 run on macOS 27.2.1 (2026-12-09)
- socktainer v1.6.1 README and ContainerCreateRoute.swift (for comparison)
- moby docker-v29.10.1 `daemon/server/router` and LocalStack 4.4.0 (for the Docker API)
- compose-go v2.17.0, and docker compose v5.7.0 internal/projectloader/loader.go and cmd/compose/config.go
- ICANN Board resolution 2024.07.29.06 (.INTERNAL reserved for private use)

## 1. Background

Apple container has no equivalent of Docker Compose. Existing tools include Container-Compose, apple-compose, dctl and socktainer. socktainer puts a Docker API in front of Apple container and remaps `network_mode: host` and `none` to the default network with a warning. How far the other three reproduce compose networking (isolation, `internal`, per-network aliases, resolving services by name) was not checked.

Constraints of Apple container:

- Every container runs in its own VM, so it can't share the Mac's network stack or another container's. `--network host` and `--network container:<name>` fail
- `--network none` gives a container only the loopback interface. `-p` is accepted with it, but nothing listens on the Mac
- There is no Docker Engine, and a unix socket bind-mounted from the Mac can't be used inside a container
- Container names and aliases are unique across all containers, stopped ones included. Aliases are fixed at creation, at most 32 per network
- Container IDs and network names are at most 63 characters. Network names can't contain uppercase letters
- The built-in DNS answers only A and AAAA queries, and answers names across networks
- Networks can't be attached to or detached from a running container
- The exit code of a stopped container is not kept
- One volume can't be mounted into two containers at the same time

## 2. Goals and scope

A general-purpose open-source tool. Users' compose files are arbitrary and may rely on network isolation and `internal`.

In scope:

- Read compose files with compose-go and run them as they are by calling the `container` CLI
- Reproduce compose networking with Apple container features (the main difference from other tools)
- A mode for running several git worktrees side by side (opt-in)
- A Go API so other programs can load and run projects the way the CLI does (`pkg/api` and `pkg/compose`)
- The part of the Docker Engine API that services mounting `/var/run/docker.sock` need (`tunagi docker-api`, experimental)

Out of scope:

- `network_mode: host`, `service:` and `container:` (rejected with the reason)
- A Docker Engine API for clients on the Mac, such as `docker compose` (socktainer covers that)
- External volume drivers (nfs, cifs), until Apple container has them
- Restarting containers automatically from a restart policy

## 3. Assumptions and constraints

- The supported floor is macOS 26 and container 1.6.0 (aliases arrived in 1.6.0). Only macOS 27.2 with container 1.7.1 has been tested; the JSON output of `container` was not checked on 1.6.0
- At startup, `container system version` is checked and older versions are rejected
- Reading `container` JSON output is confined to internal/container
- The user's `~/.config/container/config.toml` (`[dns] domain` and so on) is never touched. Changing it needs `container system stop/start`, which stops the user's other containers
- tunagi is MIT. The linked dependencies are Apache-2.0, MIT and BSD-3-Clause. apple/container is only invoked as a CLI, never linked

## 4. Overview

- Loading: compose-go, configured in the same order as docker compose v5.7.0. Docker compose labels (com.docker.compose.project, .service, .container-number, .config-hash, .project.working_dir) and container names `<project>-<service>-<n>`
- Networks: each compose network becomes a `container network create`
- Name resolution: Apple container aliases plus per-network search domains
- Changes to the user's Mac: gathered in `system setup` and `system teardown`
- Browser entry point (optional): runs only after `proxy install`, as a launchd user agent
- Container plugin (optional): `plugin install` makes tunagi available as `container compose`
- Docker API (optional, experimental): `tunagi docker-api` serves one project on a unix socket

### Packages

The layout follows docker compose: commands under `cmd/compose`, the public types under `pkg/api`, the public constructor under `pkg/compose`, and the implementation and small single-purpose packages under `internal`. The supported API for other modules is `pkg/`. `cmd/compose` exports `New` and `Main` and can be imported, but it is not part of the API.

| Package | Purpose |
| --- | --- |
| `cmd/tunagi` | `main` |
| `cmd/compose` | One file per subcommand. A command only wires flags and calls a `runXxx` function. Project operations go through `api.Service` |
| `pkg/api` | The `Service` interface, options for each operation, the settings an operation needs, the results of `Up` and `PlanUp`, labels, errors |
| `pkg/compose` | `NewComposeService`, which implements `api.Service` on top of `internal/compose` and `internal/loader` |
| `internal/loader` | Loading compose files, helper files and settings for a request from the command line, and checking for attributes that can't be reproduced |
| `internal/compose` | One file per operation, the desired state, observed state, reconcile, plan and executor |
| `internal/dns` | Name resolution: DNS labels and domains, the names each container answers to, duplicate checks, `*.localhost` names, and registering the parent domain |
| `internal/volume` | Where each volume lives, the volumes to create, mount arguments, and shared directory owners |
| `internal/container` | Calling the `container` CLI and reading its JSON output |
| `internal/naming` | Container and network names |
| `internal/hash` | Hashes that decide when to recreate |
| `internal/locker` | The build lock |
| `internal/paths` | Data and config paths |
| `internal/settings` | `config.toml` and `tunagi.toml`. Embeds `api.Settings` and adds the proxy port and the worktree flag, which only the CLI and the loader use |
| `internal/worktree` | Git worktree detection and naming |
| `internal/units` | Size formatting |
| `internal/proxy` | The `*.localhost` proxy |
| `internal/plugin` | Installing tunagi as a CLI plugin of Apple container, and the command name to show when it runs as one |
| `internal/dockerapi` | The Docker Engine API subset for services that mount docker.sock |

### How `up` runs

1. Desired state (`desired.go`, `convert.go`): what should exist, built from the compose model, including the `container run` arguments of every container
2. Observed state (`observed_state.go`): the networks, volumes, project containers and image digests that exist now
3. Reconcile (`reconcile.go`): compares the two and produces a plan (`plan.go`), an ordered list of operations: build image, create network, write files, create volume, remove container, wait until healthy, keep, start, recreate or create a container, and run to completion
4. Execute (`executor.go`): one function per operation type

Builds are executed first; then the state is observed and reconciled again, so containers are compared with the images the build produced. `up --dry-run` stops after step 3 and prints the plan, so it lists only what would change.

## 5. Detailed design

### Networks

| compose | Apple container |
| --- | --- |
| each network definition | `container network create <name>`. The name is compose's `<project>_<net>` in lowercase, shortened with a hash past 63 characters. `ipam.config.subnet` goes to `--subnet` |
| `internal: true` | `--internal` |
| `external: true` | joined, not created. If another tunagi project owns it, aliases use that project's namespace |
| a service's `networks:` | one `--network <name>,alias=...` per network |
| `ipv4_address`, `ipam` other than subnet | error |
| `network_mode: bridge` or `default` | no `--network`, so the container joins Apple container's `default` network. As with docker's bridge, it is not on the project's networks |
| `network_mode: none` | `--network none`, with no aliases or search domains. `ports` are dropped with a warning |
| `network_mode: host`, `service:`, `container:` | error with the reason |

- `down` removes the project's networks
- A hash of `internal` and the subnets is stored as a label when a network is created. If an existing network of the same name differs from the compose file, `up` fails and asks for `down`

### Name resolution

- The parent domain defaults to `tunagi.internal` and can be changed. `container system dns list` is checked for conflicts
- A service is reachable as `<service>.<net>.<project>.<parent>`. Compose `aliases`, `hostname:` and `container_name:` are mapped to the same form (1.7.1 has no `--hostname`, so the hostname inside the container does not change)
- Each label is lowercased and keeps `_` (names with `_` resolve under both musl and glibc). Characters other than letters, digits, `-` and `_` become `-`. A label that would be empty or longer than 63 characters gets a short hash
- If two names on one network are equal after lowercasing (service names, `hostname`, `aliases`, `container_name`, replica names), `up` fails before creating anything
- More than 32 names on one network is an error
- Search domains: one `--dns-search <net>.<project>.<parent>` per network the container joins
- `--network` lists non-internal networks first, then by compose `priority`. The first network decides the nameserver and the default route
- `[dns] domain` is not used. Aliases contain dots, so it is not needed
- The one-time sudo (`container system dns create <parent>`) is needed for resolution between containers too, not just from the host. The containers' nameserver is the gateway; lookups failed with NXDOMAIN before the domain was registered and succeeded after. That queries flow from the gateway through the macOS resolver is inferred from this difference
- With `scale`, the first replica gets the service name and every replica gets `<service>-<n>`. The service name points to the first replica only

### Starting and recreating

- Whether a container is recreated depends on a hash of its `container run` arguments and labels (except the labels recording which files were given), the content of its configs and secrets, and its image digest. A changed image digest (a rebuild, or a tag whose content changed after a pull) recreates the container
- Recreating builds first, then deletes the old container and creates the new one (aliases are unique, so delete must come first)
- `service_completed_successfully` targets run again in the foreground on every `up`
- Containers started by `run` get no service aliases. `run` waits for its dependencies' conditions (completion, healthy) first
- Profiles, `run [--rm] [--service-ports]`
- Interrupting a foreground `up` stops the project's containers

### depends_on and healthcheck

- `service_started` waits only for the start
- `service_healthy` runs the compose `healthcheck` with `container exec`. On every `up`, the first probe runs right away and later probes every `interval` (`start_interval` during `start_period`). `start_period` counts from when waiting begins. `retries: 0` means the default of 3
- `service_completed_successfully` targets run in the foreground without `-d`; the CLI's child process exit code decides success
- `restart` is only warned about

### Volumes

- Where a volume lives depends on whether more than one container mounts it, counted over every service in the compose file (including services left out by profiles or by naming services on the command line)
  1. Volumes mounted by two or more containers live in a host directory, `<data dir>/volumes/<name>`, shared over virtiofs
  2. Volumes used by a single container are ext4 volumes from `container volume create`
  3. File locks don't work across VMs in the shared directory, so postgres, mysql, mariadb and mongo images on a shared volume get a warning
- Projects using a shared directory are listed in `<name>.projects`. `down -v` removes its own project and deletes the directory only when no project is left. Volumes with a fixed `name:` share one directory across worktrees and projects
- Anonymous volumes are never used. tunagi creates named, labeled volumes `<project>_<service>-<n>_<hash>`, one per replica
- driver_opts: `size` and `journal` go to `--opt`. `type: none, o: bind, device:` becomes a bind mount. nfs, cifs and drivers other than local are errors
- `container cp` is not used to move content into volumes: it reports success, but the file does not arrive (1.7.1)

### configs and secrets

- Whether they come from a file, `content` or `environment`, they are mounted read-only: configs at `/<name>`, secrets at `/run/secrets/<name>`
- Content from `content` and `environment` is written to `<data dir>/projects/<project>/` and removed by `down`

### Changes to the user's Mac

- sudo is needed once, at installation. Every repository, project, worktree and network lives under one parent domain, so no further sudo is needed
- `tunagi system setup`: prints the sudo command, then runs `container system dns create <parent>`. `up` without setup stops before name resolution is needed and points to this command
- `tunagi system teardown`: removes the proxy's launchd agent and runs `container system dns delete <parent>`
- `tunagi doctor`: shows the `container` version and whether the DNS domain is registered
- Distributed with `go install`

### Container plugin (optional)

Apple container runs an unknown subcommand `<name>` as a CLI plugin. It looks for a directory `<name>` that holds a `config.toml` and the executable `bin/<name>`, first in `<install root>/libexec/container-plugins` and then in the directories of its own plugins, and execs the executable with the arguments that follow `<name>` (`DefaultCommand.swift` and `PluginLoader.swift` at the 1.7.1 tag, a15b460; the plugin directory and config file names are the same at 1.6.0). The install root is the one the running system service reports in `container system status --format json` as `paths.installRoot`, and container resolves symbolic links in the plugin directory's path.

- `tunagi plugin install` writes `config.toml` and a link `bin/compose` to the tunagi executable (the one on PATH, as for the proxy) under `<data dir>/container-plugin/compose`, and links that directory as `compose` into the plugin directory. It creates the plugin directory if it is missing, and refuses to replace a `compose` entry that it did not make
- `tunagi plugin uninstall` removes the link only if it points to tunagi's directory, then the directory
- `config.toml` holds only `abstract` and `author`. Without `servicesConfig`, container treats the plugin as a CLI plugin
- Run as a plugin, the executable sees `argv[0]` as `<plugin dir>/compose/bin/compose`. tunagi then shows `container compose` instead of `tunagi` in help and usage, through cobra's display name annotation
- Checked on container 1.7.1 on 2026-12-10, with the system started from `/opt/homebrew/bin/container`: the install root was `/opt/homebrew/`, a linked plugin directory was found, `container --help` listed it, and `container compose config` and `ps` ran tunagi

### Browser entry point (optional)

- Why: development servers often accept only `localhost` and `*.localhost` as the Host (for example vite's default `server.allowedHosts`), and Secure cookies aren't sent over http to names under the parent domain
- `tunagi proxy`: Go's `httputil.ReverseProxy`, listening on 8080 by default. Regular users can't listen on port 80
- Listens on both 127.0.0.1 and ::1 (macOS resolves `*.localhost` to `::1`)
- Rejects Hosts not of the form `<service>.<project>.localhost`. The Host is passed through unchanged
- It forwards to a port on 127.0.0.1. The first replica of a service with an HTTP port (`x-tunagi.http_port`, then the first `ports`, then the first `expose`) uses the port published by compose if there is one; otherwise a free port is chosen at creation time and published on `127.0.0.1`, and the target is stored as a label. A tunagi process started by launchd could not reach container IPs, so loopback is used
- The launchd plist records the `tunagi` found on `PATH`
- The container list is cached for 2 seconds; a miss refreshes it if the cache is older than 1 second

### Docker API for services that mount docker.sock (experimental)

Some services start containers of their own through `/var/run/docker.sock`; LocalStack's Lambda starts one per function. Apple container has no Docker Engine, so tunagi serves the part of the API such a service needs.

- `tunagi docker-api` serves one project on `<data dir>/projects/<project>/docker.sock`. `up` does not start it
- A service that mounts docker.sock gets `--ssh` instead of the mount. `up` and `run` point `SSH_AUTH_SOCK` at the project's socket, so Apple container forwards it into the container, and `DOCKER_HOST` is set to the forwarded socket. Such a service does not get the user's ssh agent
- `internal/dockerapi` turns API calls into `container` CLI calls: ping, version and info; image pull and inspect; container create, list, inspect, start, stop, logs and delete; putting files before the start; network inspect and connect. Any other call gets 501
- The API sees only its own project. Create refuses networks outside the project, binds, mounts, published ports, and tunagi's and compose's labels
- `down` removes the containers the API started
- The API keeps its state in memory, so after a restart it no longer knows its containers

### Worktree mode

- Only with `--worktree`, or `[worktree] enabled = true` in the repository's `tunagi.toml`. Otherwise tunagi behaves like docker compose
- If the compose file is in a linked git worktree (`--git-dir` differs from `--git-common-dir`), it is a secondary worktree
- A secondary worktree is named after its branch (git never checks out one branch in two worktrees). With a detached HEAD, the directory name plus a short hash
- The project name becomes `<name>-<worktree>`, passed to interpolation as `COMPOSE_PROJECT_NAME`
- Secondary worktrees don't publish `ports:`. `up` lists the unpublished ports and other ways to reach them. Loopback publishing for the browser entry point stays
- The build lock only limits the load of concurrent builds. Images built with an explicit `image:` tag are shared across worktrees; the last build wins, and the other worktree's next `up` recreates with that image
- `ls`, and `prune` for projects whose working directory is gone (containers and networks; with `-v`, the project's labeled volumes and shared directories no project uses any more)
- Per-service memory comes from `deploy.resources` in the override file; the default comes from `tunagi.toml` (Apple container's default is 1g and 4 CPUs per container)

### Helper files

| File | Contents | How it is read |
| --- | --- | --- |
| `compose.tunagi.yaml` | Changes that adapt the compose model to Apple container: environment overrides, `deploy.resources`, adding or removing `ports`, `x-tunagi.http_port` | Appended after the `compose.yaml` and `compose.override.yaml` that compose-go's `WithDefaultConfigPath` finds, and merged with compose's rules. Not added when `-f` is given (use `--tunagi-file`) |
| `tunagi.toml` | Tool behavior decided per repository: worktree mode, default memory | At the repository root |

Both live in the repository and are committed and shared with the team. Worktrees carry the same files, so they behave the same.

- `compose.tunagi.yaml` sits next to the compose file, even when that is not the repository root
- `tunagi.toml` sits at the root found by `git rev-parse --show-toplevel` from the compose file's directory. Outside git, the compose file's directory is the root

Machine settings (the parent domain, the proxy port) live only in the user's `~/.config/tunagi/config.toml` and can't be set from the repository, so sudo stays a one-time step.

The CLI passes interpolation variables, so the helper file can express values that change per worktree without touching the main compose file:

- `COMPOSE_PROJECT_NAME`: the adjusted name in worktree mode
- `TUNAGI_DOMAIN`: `<project>.<parent>`
- `TUNAGI_PUBLIC_HOST`: `<project>.localhost:<proxy port>`

For example, a compose file that embeds browser URLs as `localhost:<port>` can be adapted in the helper file:

```yaml
services:
  api:
    environment:
      S3_PUBLIC_URL: http://localstack.${TUNAGI_PUBLIC_HOST}
```

docker compose does not read `compose.tunagi.yaml`, so the helper file doesn't change docker compose's behavior.

### Public Go API

`pkg/api` and `pkg/compose` are the supported API for other modules. They take the shape of docker compose v5.7.0 (checked 2026-12-02): `pkg/api` declares the interface (`api.Compose` there, built from smaller interfaces such as `Lifecycle` and `Runner`) and `pkg/compose` has `NewComposeService`, which returns it. tunagi's interface is one `api.Service` with a method per subcommand, and `NewComposeService` takes the output writers and returns no error, because there is no Docker client to set up.

- No exported signature under `pkg/` names a type from `internal/`. Go accepts such signatures, but callers outside the module can't name the types, so the API would be unusable. `Up` returns `[]api.Container` (name, service, oneshot) instead of the desired container with its `container run` arguments, and `PlanUp` returns `api.Plan` (type, target, reason of each operation) instead of the internal plan
- `api.Settings` holds only what operations read: the parent domain, default memory and CPUs, the data directory, and whether to publish ports. The proxy port and the worktree flag stay in `internal/settings`, which embeds `api.Settings`, because only the loader and the CLI read them
- `pkg/compose` is a thin adapter over `internal/compose`. Moving the implementation itself to `pkg/compose` would export the desired state, observed state, plan and executor types that its tests use, and fix them as API
- `Service.Load` runs the same loader and checks as `tunagi up`. It adds the docker compose labels every other operation filters by, and rejects features that can't be reproduced. A project loaded with compose-go directly has neither, so the documentation tells callers to use `Load`
- `Up`, `PlanUp`, `Down` and `Run` fail when `DataDir` or `Domain` is empty. With an empty `DataDir`, `Down` would remove `projects/<name>` relative to the current directory
- `Run` names the container `<project>-<service>-run-<random>` when `RunOptions.Name` is empty, and `Exec` uses replica 1 when `ExecOptions.Index` is 0, so the zero value of the options works
- The service does not check the `container` version or the DNS domain. The CLI checks them before `up` and `run`, and `tunagi doctor` reports them. Doing it in every call would run `container system version` and `container system dns list` each time
- The module is at v0. v0.1.0 had no `pkg/` (only `cmd/compose` was importable). The API may change in a minor release; the package documentation says so

### Unsupported attributes

The compose specification makes every attribute optional and asks an implementation to warn about the ones it does not support (`01-status.md` in compose-spec/compose-spec at 6b3a2a9, checked 2026-12-10). `internal/validator` keeps one table per object (service, network, volume, config and secret) of the attributes tunagi reads, written as paths of yaml keys such as `deploy.resources.limits.cpus`. It walks the loaded object with reflection and warns about every attribute that has a value and is not in the table. The table lists what is read rather than what is not, so an attribute that a newer compose-go adds is warned about until it is classified. A test checks that every path in the tables names an attribute of the compose-go types.

The walk looks into a struct only when the table lists some of its children, and takes lists and maps as a whole. The attributes inside a list entry, such as one entry of `ports`, `volumes` or `configs`, are therefore not covered by the tables; the existing checks cover some of them. Attributes that need a specific message, such as `restart`, `hostname` and `network_mode`, keep their own checks and are listed in the table.

### Differences from docker compose

The README carries this list.

## 6. Alternatives considered

| Alternative | Why not |
| --- | --- |
| Put every container on the default network and skip networks | Silently changes the meaning of isolation and `internal` in users' compose files |
| A CoreDNS container per network (Podman style) | Apple container aliases are enough for naming. If the DNS container stops or changes address, all resolution stops |
| Build on socktainer (Docker API) | It remaps host and none to default with a warning (ContainerCreateRoute.swift), and puts a Docker API in between |
| Approximate none with an init image and nftables, and host with Lima-style forwarding | The init image must be rebuilt for every Apple container release. A leaky approximation silently lets offline setups reach the network. none now uses `--network none` |
| Bind-mount the Docker API's socket into the service | A unix socket bind-mounted from the Mac can't be used inside a container; `--ssh` forwarding can |
| Special-case LocalStack's Lambda | Handling the docker.sock mount covers every service that mounts it |
| Write names to the host's /etc/hosts | Needs sudo every time an address changes |
| Use `.internal` itself or `.test` as the parent domain | Conflicts with corporate `.internal` names and with `test` registered as in Apple's docs |
| Replace `_` with `-` in DNS names | Service names with `_` wouldn't resolve as written, and names differing only by `_` and `-` would collide |
| Forward to container IPs | A process started by launchd can't reach them |
| Derive the loopback port from a hash of the container name | Collides within 10,000 ports, and the collision is permanent because it follows from the name |
| Name worktrees after their directory | Same-named directories elsewhere and non-ASCII names collide |
| Copy image content into volumes (via container export) | Heavy for large images. Add it if it turns out to be needed |
| Ask users to put Apple container settings in the main compose file (`x-` extensions, variable defaults) | Makes users change a file shared with docker compose. The helper file avoids that |
| One file for tool settings and compose overrides | Couldn't use compose's merge rules, and `config` couldn't show the difference |
| Export only `pkg/api` (labels and options) | Other programs could recognize tunagi's containers but not run a project |
| Move every `internal` package to `pkg` | Fixes naming, DNS, volume placement and the `container` JSON parsing as API, so they couldn't change without breaking callers |

## 7. Risks and open questions

Risks:

- A new container release may change name resolution or the JSON output
- While a container is being recreated, its service name is briefly unavailable
- GitHub-hosted macOS runners don't support nested virtualization (according to GitHub's docs; not tried), so the compatibility tests run on a local Mac or a self-hosted runner
- If Apple container gains name resolution between containers on custom networks, or a network interface for user-mode network stacks, other approaches become possible
- The Docker API relies on `--ssh` forwarding, which Apple container documents for ssh agents. A change there breaks it

Open questions:

- `--network none` was run only on 1.7.1, not on the supported floor 1.6.0
- `up` says nothing when a service mounts docker.sock and no API is running. Decide whether it warns, fails or starts the API
- `tunagi start` does not point `SSH_AUTH_SOCK` at the project's socket. What the service then reaches was not checked
- Whether the Docker API should keep its state on disk
- The attributes inside list entries (`ports`, `volumes`, `configs`, `secrets`, `networks` of a service) are not covered by the unsupported attribute tables
- The specification recommends a strict mode that rejects files with unsupported attributes and a loose mode that ignores unknown attributes. Neither exists. Decide whether they are needed
- The name `compose` would shadow a plugin of the same name that a later container release ships, because container searches the user plugin directory first. Whether Apple plans one was not checked
- Under `brew services` the plugin directory is inside one Homebrew version (by reading the source; not run). `plugin install` warns, but the plugin is not reinstalled after `brew upgrade`

- `api.Settings` comes only from `Service.Load`, which fails when the compose file is gone or doesn't pass the checks. A Go caller therefore can't `Down` such a project, while the CLI can (`down` uses the unchecked loader, and `prune` uses only the machine settings). Decide whether to expose loading machine settings when a caller needs it

- Behavior when Safari doesn't accept `*.localhost` with Secure cookies (not tested in browsers)
- Name resolution under VPNs and on managed Macs whose gateway doesn't answer DNS (not tested)
- Whether non-root containers (postgres runs as uid 999) can write to shared directories (not tested)

## 8. Verification

- `go test ./...`: loading, checks, naming, golden files of the generated `container` commands, and the engine's recreate decisions. The example in `pkg/compose` is compiled but not run. The Docker API's tests use a stand-in for the `container` CLI
- The Docker API was checked by hand with LocalStack 4.4.0's Lambda on container 1.7.1 (2026-12-04). No compatibility test covers it
- Loading is compared with docker compose by hand, when compose-go or docker compose is updated: `config --format json` of both for each fixture in `internal/compose/testdata`, compared as JSON. For `helperfile`, docker compose also gets `-f compose.yaml -f compose.tunagi.yaml`, `TUNAGI_DOMAIN=shop.tunagi.internal` and `TUNAGI_PUBLIC_HOST=shop.localhost:8080`. All five matched docker compose v5.8.1 (2026-12-10). This was an opt-in test until then; from 433e9ea it looked in a directory that does not exist and compared nothing, unnoticed
- `TUNAGI_COMPAT=1`: on Apple container, checks network isolation and name resolution, `network_mode: none`, ports, bind mounts, builds, volume persistence, healthchecks, shared volumes, configs and secrets
- `golangci-lint run`: the linters and formatters in `.golangci.yaml`, with golangci-lint v2.15.0. A finding is fixed in the code; a `//nolint` names its linter and gives the reason
- Public CI (GitHub-hosted Linux and macOS runners) runs `go vet` and `go test ./...`, and `golangci-lint run` on Linux. The compatibility tests run on a local Mac
