package docker_test

import (
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gowizzard/mobyspulse/internal/docker"
)

func newClient(t *testing.T, handler http.Handler) *docker.Client {
	t.Helper()

	directory, err := os.MkdirTemp("", "mp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(directory) })

	socket := filepath.Join(directory, "docker.sock")

	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}

	server := &http.Server{Handler: handler, ReadHeaderTimeout: time.Second}
	go func() { _ = server.Serve(listener) }()

	client := docker.New(socket)
	t.Cleanup(func() {
		client.Close()
		_ = server.Close()
	})

	return client
}

func respond(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}
}

func TestPing(t *testing.T) {

	mux := http.NewServeMux()
	mux.HandleFunc("GET /_ping", respond("OK"))

	if err := newClient(t, mux).Ping(t.Context()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

}

func TestVersion(t *testing.T) {

	mux := http.NewServeMux()
	mux.HandleFunc("GET /version", respond(`{"Version":"29.1.0","ApiVersion":"1.52","Os":"linux"}`))

	version, err := newClient(t, mux).Version(t.Context())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := docker.Version{Version: "29.1.0", APIVersion: "1.52"}
	if version != expected {
		t.Errorf("got %+v, want %+v", version, expected)
	}

}

func TestContainers(t *testing.T) {

	mux := http.NewServeMux()
	mux.HandleFunc("GET /containers/json", respond(`[{"Id":"a"},{"Id":"b"}]`))

	containers, err := newClient(t, mux).Containers(t.Context())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(containers) != 2 || containers[0].ID != "a" || containers[1].ID != "b" {
		t.Errorf("got %+v", containers)
	}

}

func TestContainer(t *testing.T) {

	mux := http.NewServeMux()
	mux.HandleFunc("GET /containers/{id}/json", func(w http.ResponseWriter, r *http.Request) {
		respond(`{
			"Id": "`+r.PathValue("id")+`",
			"Created": "2025-01-05T08:58:02.123456789Z",
			"Image": "sha256:abc",
			"Name": "/mobyspulse",
			"RestartCount": 3,
			"State": {"Status": "running", "StartedAt": "2025-01-05T08:58:03Z", "Health": {"Status": "healthy"}}
		}`)(w, r)
	})

	container, err := newClient(t, mux).Container(t.Context(), "abc123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := docker.Container{
		ID:           "abc123",
		Created:      time.Date(2025, time.January, 5, 8, 58, 2, 123456789, time.UTC),
		Image:        "sha256:abc",
		Name:         "/mobyspulse",
		RestartCount: 3,
		State: docker.State{
			Status:    "running",
			StartedAt: time.Date(2025, time.January, 5, 8, 58, 3, 0, time.UTC),
			Health:    docker.Health{Status: "healthy"},
		},
	}
	if container != expected {
		t.Errorf("got %+v, want %+v", container, expected)
	}

}

func TestContainerWithoutHealthCheck(t *testing.T) {

	mux := http.NewServeMux()
	mux.HandleFunc("GET /containers/{id}/json", respond(`{"Id":"a","State":{"Status":"running","Health":null}}`))

	container, err := newClient(t, mux).Container(t.Context(), "a")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if container.State.Health.Status != "" {
		t.Errorf("got health %q, want empty", container.State.Health.Status)
	}

}

func TestImage(t *testing.T) {

	mux := http.NewServeMux()
	mux.HandleFunc("GET /images/{id}/json", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") != "sha256:abc" {
			http.NotFound(w, r)
			return
		}
		respond(`{"RepoTags":["ghcr.io/gowizzard/mobyspulse:latest"]}`)(w, r)
	})

	image, err := newClient(t, mux).Image(t.Context(), "sha256:abc")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(image.RepoTags) != 1 || image.RepoTags[0] != "ghcr.io/gowizzard/mobyspulse:latest" {
		t.Errorf("got %+v", image)
	}

}

func TestUnexpectedStatus(t *testing.T) {

	client := newClient(t, http.NotFoundHandler())

	if _, err := client.Container(t.Context(), "missing"); err == nil {
		t.Error("expected an error for status 404")
	}

}

func TestInvalidBody(t *testing.T) {

	client := newClient(t, respond("not json"))

	if _, err := client.Version(t.Context()); err == nil {
		t.Error("expected an error for an invalid body")
	}

}

func TestSocketUnavailable(t *testing.T) {

	client := docker.New(filepath.Join(t.TempDir(), "missing.sock"))
	t.Cleanup(client.Close)

	err := client.Ping(t.Context())

	var operation *net.OpError
	if !errors.As(err, &operation) {
		t.Errorf("got %v, want a dial error", err)
	}

}
