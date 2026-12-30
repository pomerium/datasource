package fleetdm

import (
	"net/http"

	"github.com/pomerium/datasource/internal/fleetdm/client"
)

// NewServer returns an http.Handler that serves a FleetDM data archive.
func NewServer(opts ...Option) (http.Handler, error) {
	cfg := newConfig(opts...)

	client, err := client.New(
		client.WithToken(cfg.apiToken),
		client.WithURL(cfg.apiURL),
		client.WithPolicies(),
		client.WithVulnerabilities(),
	)
	if err != nil {
		return nil, err
	}

	srv := server{
		cfg:    cfg,
		client: client,
	}

	mux := http.NewServeMux()
	mux.HandleFunc(http.MethodGet+" /{$}", srv.getIndexHandler)

	return mux, nil
}

type server struct {
	cfg    *config
	client *client.Client
}
