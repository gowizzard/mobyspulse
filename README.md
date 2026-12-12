<div align="center">


<img src="https://github.com/gowizzard/mobyspulse/assets/30717818/4e6286f2-eec3-416c-ade4-1819f331ae49" alt="Moby's Pulse" width="250" style="margin:50px 0;">

# Moby's Pulse

[![Go Test](https://github.com/gowizzard/mobyspulse/actions/workflows/go-test.yml/badge.svg)](https://github.com/gowizzard/mobyspulse/actions/workflows/go-test.yml) [![Docker Test](https://github.com/gowizzard/mobyspulse/actions/workflows/docker-test.yml/badge.svg)](https://github.com/gowizzard/mobyspulse/actions/workflows/docker-test.yml) [![Docker Build](https://github.com/gowizzard/mobyspulse/actions/workflows/docker-build.yml/badge.svg)](https://github.com/gowizzard/mobyspulse/actions/workflows/docker-build.yml) [![Pull Request Labels](https://github.com/gowizzard/mobyspulse/actions/workflows/pull-request-labels.yml/badge.svg)](https://github.com/gowizzard/mobyspulse/actions/workflows/pull-request-labels.yml)

A little prometheus exporter to get the restarts of containers, with multiple attributes to get specific container information.

</div>

## Features

- Exports the restart count of every running container as the metric `container_restart_count`.
- Adds the container id, name, image, status, health and timestamps as labels.
- Optional basic auth for the metrics endpoint.
- Small image that contains only the exporter binary, without a shell or package manager, and runs as an unprivileged user.
- No dependencies besides the Go standard library.

### Metrics

The exporter responds in the prometheus text format:

```text
# Moby's Pulse - Docker metrics exporter for Prometheus.
# This is a custom exporter for Docker metrics. Your system running Docker version "27.4.0" and API version "1.47" is being monitored.
# HELP container_restart_count Number of times the container has been restarted by the Docker daemon.
# TYPE container_restart_count gauge
container_restart_count{id="d21881ca074683ed47467bd952b4a1c008c59d0d70ef9686641c9cff0257a733",name="mobyspulse",image="ghcr.io/gowizzard/mobyspulse:latest",status="running",health="healthy",created="1736067482",started_at="1736067482"} 0
```

| Label        | Description                                                              |
|--------------|--------------------------------------------------------------------------|
| `id`         | The full id of the container.                                            |
| `name`       | The name of the container.                                               |
| `image`      | The first tag of the image, empty if the image has no tag.               |
| `status`     | The state of the container, for example `running` or `restarting`.       |
| `health`     | The health check state, empty if the container has no health check.      |
| `created`    | The unix timestamp of the creation of the container.                     |
| `started_at` | The unix timestamp of the last start of the container.                   |

### Endpoints

| Path       | Description                                                                |
|------------|----------------------------------------------------------------------------|
| `/metrics` | The metrics for prometheus, protected with basic auth if it is configured. |
| `/healthz` | Responds with `204` while the Docker daemon is reachable, otherwise `503`. |
| `/`        | Redirects to `/metrics`.                                                   |

If the Docker daemon is not reachable, `/metrics` responds with `502`.

## Requirements

- Docker with access to the unix socket `/var/run/docker.sock`.
- The id of the group that owns the socket, see [Docker socket permissions](#docker-socket-permissions).

## Installation

The easiest way to install Moby's Pulse is to use the provided Docker image. You can pull the image from the GitHub Container Registry:

```bash
docker pull ghcr.io/gowizzard/mobyspulse:latest
```

To start the exporter, you can use the following docker compose file:

```yaml
services:
    mobyspulse:
        container_name: mobyspulse
        environment:
            BASIC_AUTH_USERNAME: "<username>"
            BASIC_AUTH_PASSWORD: "<password>"
        volumes:
            - /var/run/docker.sock:/var/run/docker.sock:ro
        group_add:
            - "${DOCKER_GID}"
        read_only: true
        cap_drop:
            - ALL
        security_opt:
            - no-new-privileges:true
        ports:
            - "3000:3000"
        restart: unless-stopped
        image: ghcr.io/gowizzard/mobyspulse:latest
```

The exporter will be available on port 3000. The image brings its own health check, which calls `/healthz` through the binary itself with `mobyspulse healthcheck`.

### Docker socket permissions

The container runs as the unprivileged user `65532`. To read the Docker socket, it needs the group that owns the socket on the host. You can look it up with the following command and pass it as `DOCKER_GID`:

```bash
stat -c '%g' /var/run/docker.sock
```

On Docker Desktop the socket belongs to the group `0` inside the container.

Keep in mind that access to the Docker socket allows full control over the Docker daemon. Do not publish the port of the exporter to untrusted networks.

### Prometheus

Add the exporter as a scrape target to your prometheus configuration:

```yaml
scrape_configs:
    - job_name: "mobyspulse"
      basic_auth:
          username: "<username>"
          password: "<password>"
      static_configs:
          - targets: ["mobyspulse:3000"]
```

## Configuration

| Variable              | Description                                              | Default         |
|-----------------------|----------------------------------------------------------|-----------------|
| `BASIC_AUTH_USERNAME` | The username for the basic auth of the metrics endpoint. | not set         |
| `BASIC_AUTH_PASSWORD` | The password for the basic auth of the metrics endpoint. | not set         |
| `TZ`                  | The time zone of the timestamps in the log.              | `Europe/Berlin` |

If you want to use the exporter without basic auth, remove both variables. If only one of them is set, or one of them is empty, the exporter refuses to start.

## Development

You need Go in the version of the `go.mod` file and Docker. The Makefile contains the common tasks:

| Command            | Description                                                       |
|--------------------|-------------------------------------------------------------------|
| `make fmt`         | Formats the source code.                                          |
| `make vet`         | Checks the source code with `go vet`.                             |
| `make test`        | Runs the tests and benchmarks with the race detector.             |
| `make coverage`    | Runs the tests and opens the coverage report.                     |
| `make run`         | Starts the exporter on your machine.                              |
| `make build`       | Builds the static binary `mobyspulse`.                            |
| `make development` | Builds the image and restarts the container on every code change. |

The tests do not need a running Docker daemon.

## Help & Support

If you found a bug or miss a feature, please open an [issue](https://github.com/gowizzard/mobyspulse/issues/new/choose).
