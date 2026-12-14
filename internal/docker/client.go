// Package docker provides a minimal read-only client for the Docker Engine API over a unix socket.
package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

// DefaultSocket is the path of the Docker unix socket inside the container.
const DefaultSocket = "/var/run/docker.sock"

const (
	dialTimeout     = 5 * time.Second
	idleConnTimeout = 90 * time.Second
	maxIdleConns    = 16
	maxDrainBytes   = 64 << 10
)

// Client talks to the Docker Engine API. It is safe for concurrent use.
type Client struct {
	http *http.Client
}

// Version holds the fields of the version endpoint that are exported as metrics.
type Version struct {
	Version    string `json:"Version"`
	APIVersion string `json:"ApiVersion"`
}

// ContainerSummary is one entry of the container list endpoint.
type ContainerSummary struct {
	ID string `json:"Id"`
}

// Container is the response of the container inspect endpoint.
type Container struct {
	ID           string    `json:"Id"`
	Created      time.Time `json:"Created"`
	Image        string    `json:"Image"`
	Name         string    `json:"Name"`
	RestartCount int       `json:"RestartCount"`
	State        State     `json:"State"`
}

// State is the runtime state of a container.
type State struct {
	Status    string    `json:"Status"`
	StartedAt time.Time `json:"StartedAt"`
	Health    Health    `json:"Health"`
}

// Health is the health check state of a container.
type Health struct {
	Status string `json:"Status"`
}

// Image is the response of the image inspect endpoint.
type Image struct {
	RepoTags []string `json:"RepoTags"`
}

// New returns a client that connects to the Docker daemon through the given unix socket.
func New(socket string) *Client {
	dialer := &net.Dialer{Timeout: dialTimeout}
	return &Client{
		http: &http.Client{
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					return dialer.DialContext(ctx, "unix", socket)
				},
				MaxIdleConns:        maxIdleConns,
				MaxIdleConnsPerHost: maxIdleConns,
				IdleConnTimeout:     idleConnTimeout,
			},
		},
	}
}

// Close releases the idle connections to the Docker daemon.
func (c *Client) Close() {
	c.http.CloseIdleConnections()
}

// Ping reports whether the Docker daemon is reachable.
func (c *Client) Ping(ctx context.Context) error {
	return c.get(ctx, "/_ping", nil)
}

// Version returns the version of the Docker daemon.
func (c *Client) Version(ctx context.Context) (Version, error) {
	var version Version
	err := c.get(ctx, "/version", &version)
	return version, err
}

// Containers lists the running containers.
func (c *Client) Containers(ctx context.Context) ([]ContainerSummary, error) {
	var containers []ContainerSummary
	err := c.get(ctx, "/containers/json", &containers)
	return containers, err
}

// Container inspects the container with the given id.
func (c *Client) Container(ctx context.Context, id string) (Container, error) {
	var container Container
	err := c.get(ctx, "/containers/"+id+"/json", &container)
	return container, err
}

// Image inspects the image with the given id.
func (c *Client) Image(ctx context.Context, id string) (Image, error) {
	var image Image
	err := c.get(ctx, "/images/"+id+"/json", &image)
	return image, err
}

func (c *Client) get(ctx context.Context, path string, v any) error {
	target := url.URL{Scheme: "http", Host: "docker", Path: path}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return fmt.Errorf("docker: build request for %s: %w", path, err)
	}

	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("docker: get %s: %w", path, err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, maxDrainBytes))
		_ = response.Body.Close()
	}()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("docker: get %s: unexpected status %s", path, response.Status)
	}

	if v == nil {
		return nil
	}

	if err := json.NewDecoder(response.Body).Decode(v); err != nil {
		return fmt.Errorf("docker: decode %s: %w", path, err)
	}

	return nil
}
