# tunagi

[![release](https://img.shields.io/github/v/release/sasaron/tunagi)](https://github.com/sasaron/tunagi/releases)
[![go.dev docs](https://img.shields.io/badge/go.dev-docs-007d9c?logo=go&logoColor=white)](https://pkg.go.dev/github.com/sasaron/tunagi)
[![ci](https://img.shields.io/github/actions/workflow/status/sasaron/tunagi/ci.yml?branch=main&label=ci&logo=github)](https://github.com/sasaron/tunagi/actions/workflows/ci.yml)
[![openssf scorecard](https://api.scorecard.dev/projects/github.com/sasaron/tunagi/badge)](https://scorecard.dev/viewer/?uri=github.com/sasaron/tunagi)

Run `docker-compose.yml` files on [Apple container](https://github.com/apple/container), with compose networking intact.

tunagi reads compose files with [compose-go](https://github.com/compose-spec/compose-go) (the loader docker compose uses) and runs them by calling the `container` CLI. Each compose network becomes an Apple container network, services find each other by name, `internal` networks stay offline, and two projects with a `db` service never see each other's `db`.

## Requirements

- macOS 26 or later on Apple silicon
- [Apple container](https://github.com/apple/container) 1.6.0 or later (tested with 1.7.1), started with `container system start`

## Install

```sh
go install github.com/sasaron/tunagi/cmd/tunagi@latest
```

Then register the DNS domain containers use to find each other. This is the only step that needs sudo, and it is needed once per Mac:

```sh
tunagi system setup
tunagi doctor
```

`tunagi system teardown` undoes it.

### As a container plugin

To run tunagi as `container compose`, install it as a CLI plugin of Apple container while the container system is running:

```sh
tunagi plugin install
container compose up -d
```

This links a plugin directory kept in tunagi's data directory into `<install root>/libexec/container-plugins/compose`, where the install root is the one `container system status` reports. `tunagi plugin uninstall` removes the link and the directory.

If the container system was started from a versioned Homebrew path, as `brew services` does, the plugin directory belongs to that version and `brew upgrade` removes the plugin. `plugin install` warns about this. Start the system with `container system start` from the `container` on your PATH, and run `plugin install` again.

## Usage

The commands and flags follow docker compose:

```sh
tunagi up -d
tunagi ps
tunagi logs -f web
tunagi exec db psql -U postgres
tunagi run --rm app ./migrate
tunagi down -v
```

Also available: `config`, `stop`, `start`, `restart`, `pull`, `ls`, `prune`, and `up --dry-run` to print what `up` would change (create, recreate, start or keep each container) without changing anything.

Global flags (`-f`, `-p`, `--profile`, `--env-file`, `--project-directory`) go before the subcommand.

### Reaching services

From another container on the same network, use the service name, as with docker compose. From the Mac, every service is reachable as

```
<service>.<network>.<project>.tunagi.internal
```

on its original port, without publishing anything. For example, `db.default.shop.tunagi.internal:5432`.

### Browser entry point

Development servers often only accept `localhost`, and Secure cookies need a secure context. `tunagi proxy` serves every running service with an HTTP port at

```
http://<service>.<project>.localhost:8080
```

Run it in a terminal, or install it as a login item with `tunagi proxy install` (`proxy uninstall` removes it). The HTTP port is taken from `x-tunagi.http_port`, then the first `ports` entry, then the first `expose` entry.

### Several git worktrees

With `--worktree`, or with this in `tunagi.toml` at the repository root:

```toml
[worktree]
enabled = true
```

each linked worktree gets its own project, named `<project>-<branch>`, and does not publish `ports:`. The main checkout behaves as usual. Use the names above to reach services in other worktrees.

### Adapting a compose file without changing it

Put a `compose.tunagi.yaml` next to your compose file. tunagi merges it after `compose.override.yaml`; docker compose ignores it. These variables are available for interpolation:

- `COMPOSE_PROJECT_NAME`
- `TUNAGI_DOMAIN`: `<project>.tunagi.internal`
- `TUNAGI_PUBLIC_HOST`: `<project>.localhost:8080`

```yaml
services:
  api:
    environment:
      PUBLIC_URL: http://web.${TUNAGI_PUBLIC_HOST}
    deploy:
      resources:
        limits:
          memory: 2g
```

### Settings

| File | Settings |
| --- | --- |
| `~/.config/tunagi/config.toml` | `domain` (parent DNS domain), `[proxy] port`, `[defaults] memory` and `cpus` |
| `tunagi.toml` at the repository root | `[worktree] enabled`, `[defaults] memory` and `cpus` |

## Differences from docker compose

Apple container runs each container in its own VM, which rules out some features and changes others.

Rejected with an error:

- `network_mode: host`, `service:` and `container:`. `network_mode: none` works
- Fixed addresses (`ipv4_address`) and `ipam` settings other than `subnet`
- Network and volume drivers other than the defaults, and nfs or cifs volumes
- An external volume mounted by more than one container
- Two names that are equal on one network after lowercasing (service names, `hostname`, `aliases`, `container_name`)
- `depends_on` with `service_healthy` on a service without a `healthcheck` in the compose file (image `HEALTHCHECK`s are not read)

Behaves differently:

- Attributes tunagi does not read, such as `stop_signal`, `logging`, `volumes_from`, `privileged` or `deploy.resources.reservations`, are ignored with a warning
- `restart` policies are ignored
- `hostname:` does not change the hostname inside the container; it becomes a name other containers can resolve
- The service name of a scaled service points to the first replica only
- Services on other networks can't be reached, but their full names still resolve
- `internal` networks still reach the Mac itself. A service only on `internal` networks can't resolve other services by name
- After a service is recreated, its name may return the old address for a few seconds. Without restart policies, a dependent that fails to connect stays stopped
- Changing a network's `internal` or `subnet` needs `down` first
- Empty volumes don't receive the image's content at the mount path, and image `VOLUME` declarations don't create volumes
- Named volumes mounted by more than one container live in a host directory. File locks don't work across containers there
- An ext4 volume used by one running service can't be mounted by `run` at the same time
- Healthchecks run only while `up` or `run` waits for a dependency
- External configs and secrets are not supported, and their `uid`, `gid` and `mode` are ignored
- File change notifications from the Mac don't reach containers. Use polling in file watchers
- Each container gets 1 GiB of memory and 4 CPUs unless the compose file or a setting says otherwise

## Go API

Other programs can load and run projects the way the CLI does, with [`pkg/compose`](https://pkg.go.dev/github.com/sasaron/tunagi/pkg/compose) and the types in [`pkg/api`](https://pkg.go.dev/github.com/sasaron/tunagi/pkg/api). The API may change before v1.

```go
svc := compose.NewComposeService(os.Stdout, os.Stderr)
p, s, err := svc.Load(ctx, api.ProjectOptions{ProjectDir: "."})
if err != nil {
	return err
}
_, err = svc.Up(ctx, p, s, api.UpOptions{})
```

## Development

```sh
go test ./...
golangci-lint run                        # the linters and formatters in .golangci.yaml
TUNAGI_PARITY=1 go test ./cmd/compose/   # compare `config` with docker compose
TUNAGI_COMPAT=1 go test ./cmd/compose/   # run fixtures on Apple container
```

The design and its reasons are in [docs/design.md](docs/design.md).

## License

MIT
