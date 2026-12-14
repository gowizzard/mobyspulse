package handler_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gowizzard/mobyspulse/internal/docker"
	"github.com/gowizzard/mobyspulse/internal/handler"
)

var errUnavailable = errors.New("unavailable")

type fake struct {
	pingErr       error
	versionErr    error
	containersErr error
	containers    map[string]docker.Container
	order         []string
	images        map[string]docker.Image
	imageCalls    atomic.Int64
}

func (f *fake) Ping(context.Context) error {
	return f.pingErr
}

func (f *fake) Version(context.Context) (docker.Version, error) {
	return docker.Version{Version: "29.1.0", APIVersion: "1.52"}, f.versionErr
}

func (f *fake) Containers(context.Context) ([]docker.ContainerSummary, error) {
	summaries := make([]docker.ContainerSummary, 0, len(f.order))
	for _, id := range f.order {
		summaries = append(summaries, docker.ContainerSummary{ID: id})
	}
	return summaries, f.containersErr
}

func (f *fake) Container(_ context.Context, id string) (docker.Container, error) {
	container, ok := f.containers[id]
	if !ok {
		return docker.Container{}, errUnavailable
	}
	return container, nil
}

func (f *fake) Image(_ context.Context, id string) (docker.Image, error) {
	f.imageCalls.Add(1)
	image, ok := f.images[id]
	if !ok {
		return docker.Image{}, errUnavailable
	}
	return image, nil
}

func logger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func scrape(t *testing.T, client *fake) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil)
	handler.Metrics(client, logger()).ServeHTTP(recorder, request)
	return recorder
}

func TestMetrics(t *testing.T) {

	created := time.Unix(1736067482, 0)

	client := &fake{
		order: []string{"b", "gone", "a"},
		containers: map[string]docker.Container{
			"a": {
				ID:           "a",
				Created:      created,
				Image:        "sha256:one",
				Name:         "/mobyspulse",
				RestartCount: 2,
				State:        docker.State{Status: "running", StartedAt: created, Health: docker.Health{Status: "healthy"}},
			},
			"b": {
				ID:      "b",
				Created: created,
				Image:   "sha256:two",
				Name:    `/we"ird\name`,
				State:   docker.State{Status: "restarting", StartedAt: created},
			},
		},
		images: map[string]docker.Image{
			"sha256:one": {RepoTags: []string{"ghcr.io/gowizzard/mobyspulse:latest", "other"}},
		},
	}

	recorder := scrape(t, client)

	if recorder.Code != http.StatusOK {
		t.Fatalf("got status %d, want %d", recorder.Code, http.StatusOK)
	}

	if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/plain; version=0.0.4") {
		t.Errorf("got content type %q", got)
	}

	expected := `# Moby's Pulse - Docker metrics exporter for Prometheus.
# This is a custom exporter for Docker metrics. Your system running Docker version "29.1.0" and API version "1.52" is being monitored.
# HELP container_restart_count Number of times the container has been restarted by the Docker daemon.
# TYPE container_restart_count gauge
container_restart_count{id="b",name="we\"ird\\name",image="",status="restarting",health="",created="1736067482",started_at="1736067482"} 0
container_restart_count{id="a",name="mobyspulse",image="ghcr.io/gowizzard/mobyspulse:latest",status="running",health="healthy",created="1736067482",started_at="1736067482"} 2
`

	if got := recorder.Body.String(); got != expected {
		t.Errorf("got body:\n%s\nwant:\n%s", got, expected)
	}

}

func TestMetricsInspectsEveryImageOnce(t *testing.T) {

	client := &fake{
		containers: map[string]docker.Container{},
		images:     map[string]docker.Image{"sha256:one": {RepoTags: []string{"shared:latest"}}},
	}

	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"} {
		client.order = append(client.order, id)
		client.containers[id] = docker.Container{ID: id, Image: "sha256:one"}
	}

	recorder := scrape(t, client)

	if got := strings.Count(recorder.Body.String(), `image="shared:latest"`); got != len(client.order) {
		t.Errorf("got %d samples with the image tag, want %d", got, len(client.order))
	}

	if got := client.imageCalls.Load(); got != 1 {
		t.Errorf("got %d image requests, want 1", got)
	}

}

func TestMetricsDockerUnavailable(t *testing.T) {

	tests := []struct {
		name   string
		client *fake
	}{
		{name: "VERSION_FAILED", client: &fake{versionErr: errUnavailable}},
		{name: "CONTAINERS_FAILED", client: &fake{containersErr: errUnavailable}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if recorder := scrape(t, tt.client); recorder.Code != http.StatusBadGateway {
				t.Errorf("got status %d, want %d", recorder.Code, http.StatusBadGateway)
			}
		})
	}

}

func TestHealth(t *testing.T) {

	tests := []struct {
		name     string
		client   *fake
		expected int
	}{
		{name: "DOCKER_AVAILABLE", client: &fake{}, expected: http.StatusNoContent},
		{name: "DOCKER_UNAVAILABLE", client: &fake{pingErr: errUnavailable}, expected: http.StatusServiceUnavailable},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			recorder := httptest.NewRecorder()
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil)

			handler.Health(tt.client, logger()).ServeHTTP(recorder, request)

			if recorder.Code != tt.expected {
				t.Errorf("got status %d, want %d", recorder.Code, tt.expected)
			}

		})
	}

}

func TestFavicon(t *testing.T) {

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/favicon.ico", nil)

	handler.Favicon(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Errorf("got status %d, want %d", recorder.Code, http.StatusOK)
	}

	if got := recorder.Header().Get("Content-Type"); got != "image/x-icon" {
		t.Errorf("got content type %q, want %q", got, "image/x-icon")
	}

	if recorder.Body.Len() == 0 {
		t.Error("got an empty body")
	}

}
