// Package router is to define the different router for the http server.
package router

import (
	"log/slog"
	"net/http"

	"github.com/gowizzard/mobyspulse/internal/handler"
	"github.com/gowizzard/mobyspulse/internal/middleware"
)

// Docker is the part of the Docker client that the handlers need.
type Docker interface {
	handler.Inspector
	handler.Pinger
}

// Handler returns the http handler with all routes registered. The metrics route is protected with basic auth if
// credentials are given.
func Handler(client Docker, credentials *middleware.Credentials, logger *slog.Logger) http.Handler {

	authentication := middleware.Authentication(credentials)

	mux := http.NewServeMux()
	mux.Handle("GET /{$}", http.RedirectHandler("/metrics", http.StatusMovedPermanently))
	mux.HandleFunc("GET /favicon.ico", handler.Favicon)
	mux.Handle("GET /healthz", handler.Health(client, logger))
	mux.Handle("GET /metrics", authentication(handler.Metrics(client, logger)))

	return mux

}
