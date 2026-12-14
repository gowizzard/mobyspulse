package handler

import (
	"bytes"
	"context"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gowizzard/mobyspulse/internal/docker"
)

const (
	scrapeTimeout   = 10 * time.Second
	scrapeWorkers   = 8
	sampleSizeHint  = 320
	metricName      = "container_restart_count"
	metricsMimeType = "text/plain; version=0.0.4; charset=utf-8"
)

var labelEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

// Inspector is the part of the Docker client that is needed to collect the metrics.
type Inspector interface {
	Version(ctx context.Context) (docker.Version, error)
	Containers(ctx context.Context) ([]docker.ContainerSummary, error)
	Container(ctx context.Context, id string) (docker.Container, error)
	Image(ctx context.Context, id string) (docker.Image, error)
}

// Metrics returns the handler that prometheus scrapes. It responds with the restart count of every running container
// in the prometheus text exposition format. Containers that disappear during a scrape are skipped.
func Metrics(client Inspector, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		ctx, cancel := context.WithTimeout(r.Context(), scrapeTimeout)
		defer cancel()

		version, err := client.Version(ctx)
		if err != nil {
			logger.ErrorContext(ctx, "Get the version information from docker unix socket.", "err", err)
			http.Error(w, http.StatusText(http.StatusBadGateway), http.StatusBadGateway)
			return
		}

		summaries, err := client.Containers(ctx)
		if err != nil {
			logger.ErrorContext(ctx, "Get the container list from docker unix socket.", "err", err)
			http.Error(w, http.StatusText(http.StatusBadGateway), http.StatusBadGateway)
			return
		}

		containers := inspectContainers(ctx, client, logger, summaries)
		tags := imageTags(ctx, client, logger, containers)

		var b bytes.Buffer
		b.Grow(512 + len(containers)*sampleSizeHint)

		b.WriteString("# Moby's Pulse - Docker metrics exporter for Prometheus.\n")
		b.WriteString(`# This is a custom exporter for Docker metrics. Your system running Docker version "`)
		b.WriteString(strings.ReplaceAll(version.Version, "\n", " "))
		b.WriteString(`" and API version "`)
		b.WriteString(strings.ReplaceAll(version.APIVersion, "\n", " "))
		b.WriteString("\" is being monitored.\n")
		b.WriteString("# HELP " + metricName + " Number of times the container has been restarted by the Docker daemon.\n")
		b.WriteString("# TYPE " + metricName + " gauge\n")

		for _, container := range containers {
			writeSample(&b, container, tags[container.Image])
		}

		w.Header().Set("Content-Type", metricsMimeType)
		if _, err := w.Write(b.Bytes()); err != nil {
			logger.ErrorContext(ctx, "Write the metrics response.", "err", err)
		}

	})
}

func inspectContainers(ctx context.Context, client Inspector, logger *slog.Logger, summaries []docker.ContainerSummary) []docker.Container {

	inspected := make([]*docker.Container, len(summaries))

	forEach(summaries, func(index int, summary docker.ContainerSummary) {
		container, err := client.Container(ctx, summary.ID)
		if err != nil {
			logger.WarnContext(ctx, "Get the container information from docker unix socket.", "id", summary.ID, "err", err)
			return
		}
		inspected[index] = &container
	})

	containers := make([]docker.Container, 0, len(inspected))
	for _, container := range inspected {
		if container != nil {
			containers = append(containers, *container)
		}
	}

	return containers

}

func imageTags(ctx context.Context, client Inspector, logger *slog.Logger, containers []docker.Container) map[string]string {

	unique := make(map[string]struct{}, len(containers))
	for _, container := range containers {
		unique[container.Image] = struct{}{}
	}

	ids := slices.Collect(maps.Keys(unique))
	resolved := make([]string, len(ids))

	forEach(ids, func(index int, id string) {
		image, err := client.Image(ctx, id)
		if err != nil {
			logger.WarnContext(ctx, "Get the image information from docker unix socket.", "id", id, "err", err)
			return
		}
		if len(image.RepoTags) > 0 {
			resolved[index] = image.RepoTags[0]
		}
	})

	tags := make(map[string]string, len(ids))
	for index, id := range ids {
		tags[id] = resolved[index]
	}

	return tags

}

func forEach[T any](items []T, fn func(index int, item T)) {

	var wg sync.WaitGroup
	slots := make(chan struct{}, scrapeWorkers)

	for index, item := range items {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			fn(index, item)
		})
	}

	wg.Wait()

}

func writeSample(b *bytes.Buffer, container docker.Container, image string) {

	b.WriteString(metricName)
	b.WriteByte('{')
	writeLabel(b, "id", container.ID)
	b.WriteByte(',')
	writeLabel(b, "name", strings.TrimPrefix(container.Name, "/"))
	b.WriteByte(',')
	writeLabel(b, "image", image)
	b.WriteByte(',')
	writeLabel(b, "status", container.State.Status)
	b.WriteByte(',')
	writeLabel(b, "health", container.State.Health.Status)
	b.WriteByte(',')
	writeLabel(b, "created", strconv.FormatInt(container.Created.Unix(), 10))
	b.WriteByte(',')
	writeLabel(b, "started_at", strconv.FormatInt(container.State.StartedAt.Unix(), 10))
	b.WriteString("} ")
	b.WriteString(strconv.Itoa(container.RestartCount))
	b.WriteByte('\n')

}

func writeLabel(b *bytes.Buffer, key, value string) {
	b.WriteString(key)
	b.WriteString(`="`)
	_, _ = labelEscaper.WriteString(b, value)
	b.WriteByte('"')
}
