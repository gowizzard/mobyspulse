// Package main provides the entry point for the application. It initializes the service and starts the http server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gowizzard/mobyspulse/internal/docker"
	"github.com/gowizzard/mobyspulse/internal/middleware"
	"github.com/gowizzard/mobyspulse/internal/router"
)

const (
	address            = ":3000"
	healthcheckCommand = "healthcheck"
	healthcheckURL     = "http://127.0.0.1:3000/healthz"
	startupTimeout     = 5 * time.Second
	shutdownTimeout    = 10 * time.Second
	readHeaderTimeout  = 5 * time.Second
	readTimeout        = 10 * time.Second
	writeTimeout       = 30 * time.Second
	idleTimeout        = 2 * time.Minute
	maxHeaderBytes     = 1 << 16
)

// main starts the service, or runs the container health check if the first argument is "healthcheck".
func main() {

	handler := slog.NewTextHandler(os.Stdout, nil)
	logger := slog.New(handler)

	var err error
	if len(os.Args) > 1 && os.Args[1] == healthcheckCommand {
		err = healthcheck()
	} else {
		err = serve(handler, logger)
	}

	if err != nil {
		logger.Error("Stop the mobyspulse service.", "err", err)
		os.Exit(1)
	}

}

// serve pings the docker unix socket, starts the http server and shuts it down gracefully on SIGINT or SIGTERM.
func serve(handler slog.Handler, logger *slog.Logger) error {

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info("Start the mobyspulse service.")

	credentials, err := middleware.CredentialsFromEnv()
	if err != nil {
		return err
	}
	if credentials != nil {
		logger.Info("Basic auth is enabled.")
	}

	client := docker.New(docker.DefaultSocket)
	defer client.Close()

	pingCtx, cancel := context.WithTimeout(ctx, startupTimeout)
	err = client.Ping(pingCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("ping the docker unix socket: %w", err)
	}
	logger.Info("Ping the docker unix socket.", "status", http.StatusOK)

	server := &http.Server{
		Addr:              address,
		Handler:           router.Handler(client, credentials, logger),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(handler, slog.LevelError),
	}

	failed := make(chan error, 1)
	go func() {
		failed <- server.ListenAndServe()
	}()

	select {
	case err := <-failed:
		return fmt.Errorf("listen and serve the http requests: %w", err)
	case <-ctx.Done():
	}

	logger.Info("Shutdown the http server.")

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown the http server: %w", err)
	}

	return nil

}

// healthcheck requests the health endpoint of the running service, so that the image needs no extra tooling.
func healthcheck() error {

	client := &http.Client{Timeout: startupTimeout}

	response, err := client.Get(healthcheckURL)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusNoContent {
		return errors.New("health check returned " + response.Status)
	}

	return nil

}
