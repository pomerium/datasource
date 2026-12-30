package fleetdm_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pomerium/datasource/internal/fleetdm"
)

func TestNewServer(t *testing.T) {
	t.Parallel()

	var upstreamCalls atomic.Int32
	upstreamMux := http.NewServeMux()
	upstreamMux.HandleFunc(http.MethodGet+" /api/v1/fleet/queries/0/report", func(w http.ResponseWriter, _ *http.Request) {
		upstreamCalls.Add(1)
		_, _ = w.Write([]byte(`{"results":[]}`))
	})
	upstreamMux.HandleFunc(http.MethodGet+" /api/v1/fleet/hosts", func(w http.ResponseWriter, _ *http.Request) {
		upstreamCalls.Add(1)
		_, _ = w.Write([]byte(`{"hosts":[]}`))
	})
	upstreamMux.HandleFunc(http.MethodGet+" /api/v1/fleet/teams", func(w http.ResponseWriter, _ *http.Request) {
		upstreamCalls.Add(1)
		_, _ = w.Write([]byte(`{"teams":[]}`))
	})
	upstreamMux.HandleFunc(http.MethodGet+" /api/latest/fleet/policies", func(w http.ResponseWriter, _ *http.Request) {
		upstreamCalls.Add(1)
		_, _ = w.Write([]byte(`{"policies":[]}`))
	})
	upstream := httptest.NewServer(upstreamMux)
	t.Cleanup(upstream.Close)

	h, err := fleetdm.NewServer(fleetdm.WithAPIURL(upstream.URL))
	require.NoError(t, err)

	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodHead, srv.URL+"/", nil)
	require.NoError(t, err)
	res, err := srv.Client().Do(req)
	require.NoError(t, err)
	body, err := io.ReadAll(res.Body)
	require.NoError(t, res.Body.Close())
	require.NoError(t, err)
	assert.Equal(t, http.StatusMethodNotAllowed, res.StatusCode)
	assert.Equal(t, http.MethodGet, res.Header.Get("Allow"))
	assert.Empty(t, body)
	assert.Zero(t, upstreamCalls.Load())

	req, err = http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/", nil)
	require.NoError(t, err)
	res, err = srv.Client().Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	assert.Equal(t, http.StatusMethodNotAllowed, res.StatusCode)
	assert.Zero(t, upstreamCalls.Load())

	req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/other", nil)
	require.NoError(t, err)
	res, err = srv.Client().Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	assert.Equal(t, http.StatusNotFound, res.StatusCode)
	assert.Zero(t, upstreamCalls.Load())

	req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/", nil)
	require.NoError(t, err)
	res, err = srv.Client().Do(req)
	require.NoError(t, err)
	body, err = io.ReadAll(res.Body)
	require.NoError(t, res.Body.Close())
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.Equal(t, "application/zip", res.Header.Get("Content-Type"))
	assert.Equal(t, "attachment; filename=fleetdm.zip", res.Header.Get("Content-Disposition"))
	assert.NotEmpty(t, body)
	assert.Equal(t, int32(4), upstreamCalls.Load())
}
