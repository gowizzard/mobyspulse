package handler

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

const healthTimeout = 5 * time.Second

// Pinger is the part of the Docker client that is needed to check the health of the service.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Health returns the handler for the container health check. It responds with 200 while the Docker daemon is
// reachable and with 503 otherwise.
func Health(client Pinger, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
		defer cancel()

		if err := client.Ping(ctx); err != nil {
			logger.ErrorContext(ctx, "Ping the docker unix socket.", "err", err)
			http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
			return
		}

		w.WriteHeader(http.StatusNoContent)

	})
}
