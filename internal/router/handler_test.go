package router_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gowizzard/mobyspulse/internal/docker"
	"github.com/gowizzard/mobyspulse/internal/middleware"
	"github.com/gowizzard/mobyspulse/internal/router"
)

type fake struct{}

func (fake) Ping(context.Context) error {
	return nil
}

func (fake) Version(context.Context) (docker.Version, error) {
	return docker.Version{}, nil
}

func (fake) Containers(context.Context) ([]docker.ContainerSummary, error) {
	return nil, nil
}

func (fake) Container(context.Context, string) (docker.Container, error) {
	return docker.Container{}, nil
}

func (fake) Image(context.Context, string) (docker.Image, error) {
	return docker.Image{}, nil
}

func TestHandler(t *testing.T) {

	credentials := &middleware.Credentials{Username: "moby", Password: "pulse"}

	tests := []struct {
		name          string
		method        string
		path          string
		authenticated bool
		expected      int
	}{
		{name: "METRICS_REDIRECT", method: http.MethodGet, path: "/", expected: http.StatusMovedPermanently},
		{name: "FAVICON_HANDLER", method: http.MethodGet, path: "/favicon.ico", expected: http.StatusOK},
		{name: "HEALTH_HANDLER", method: http.MethodGet, path: "/healthz", expected: http.StatusNoContent},
		{name: "METRICS_HANDLER", method: http.MethodGet, path: "/metrics", authenticated: true, expected: http.StatusOK},
		{name: "METRICS_UNAUTHORIZED", method: http.MethodGet, path: "/metrics", expected: http.StatusUnauthorized},
		{name: "METRICS_WRONG_METHOD", method: http.MethodPost, path: "/metrics", authenticated: true, expected: http.StatusMethodNotAllowed},
		{name: "UNKNOWN_PATH", method: http.MethodGet, path: "/unknown", expected: http.StatusNotFound},
	}

	handler := router.Handler(fake{}, credentials, slog.New(slog.DiscardHandler))

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			request := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, nil)
			if tt.authenticated {
				request.SetBasicAuth(credentials.Username, credentials.Password)
			}

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)

			if recorder.Code != tt.expected {
				t.Errorf("got status %d, want %d", recorder.Code, tt.expected)
			}

			if tt.expected == http.StatusMovedPermanently && recorder.Header().Get("Location") != "/metrics" {
				t.Errorf("got location %q, want %q", recorder.Header().Get("Location"), "/metrics")
			}

		})
	}

}
