package bamboohr_test

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pomerium/datasource/internal/bamboohr"
	"github.com/pomerium/datasource/internal/server"
)

func TestAPI(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	mux := http.NewServeMux()
	mux.HandleFunc(http.MethodPost+" /api/gateway.php/{company}/v1/reports/custom", func(w http.ResponseWriter, r *http.Request) {
		p := path.Join("testdata", fmt.Sprintf("employees-company-%s.json", r.PathValue("company")))
		data, err := os.ReadFile(p)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		_, _ = w.Write(data)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	base, err := url.Parse(srv.URL)
	require.NoError(t, err, srv.URL)

	req := bamboohr.EmployeeRequest{
		Auth: bamboohr.Auth{
			BaseURL:   base.ResolveReference(&url.URL{Path: "/api/gateway.php/"}),
			Subdomain: "test",
		},
	}
	client := server.NewDebugClient(http.DefaultClient, zerolog.New(os.Stdout))
	_, err = bamboohr.GetAllEmployees(ctx, client, req)
	require.NoError(t, err, "get employees")
}

func TestNewServer(t *testing.T) {
	t.Parallel()

	var upstreamCalls atomic.Int32
	upstreamMux := http.NewServeMux()
	upstreamMux.HandleFunc(http.MethodPost+" /api/gateway.php/{company}/v1/reports/custom", func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls.Add(1)
		p := path.Join("testdata", fmt.Sprintf("employees-company-%s.json", r.PathValue("company")))
		data, err := os.ReadFile(p)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		_, _ = w.Write(data)
	})
	upstreamMux.HandleFunc(http.MethodGet+" /api/gateway.php/{company}/v1/time_off/whos_out", func(w http.ResponseWriter, _ *http.Request) {
		upstreamCalls.Add(1)
		_, _ = w.Write([]byte(`[]`))
	})
	upstream := httptest.NewServer(upstreamMux)
	t.Cleanup(upstream.Close)

	base, err := url.Parse(upstream.URL)
	require.NoError(t, err)

	var logBuf bytes.Buffer
	h := bamboohr.NewServer(
		bamboohr.EmployeeRequest{
			Auth: bamboohr.Auth{
				BaseURL:   base.ResolveReference(&url.URL{Path: "/api/gateway.php/"}),
				Subdomain: "test",
			},
			Location: time.UTC,
		},
		upstream.Client(),
		zerolog.New(&logBuf),
	)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	for _, tc := range []struct {
		endpoint  string
		wantCalls int32
	}{
		{"/employees/all", 1},
		{"/employees/available", 2},
	} {
		upstreamCalls.Store(0)

		req, err := http.NewRequestWithContext(t.Context(), http.MethodHead, srv.URL+tc.endpoint, nil)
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

		req, err = http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+tc.endpoint, nil)
		require.NoError(t, err)
		res, err = srv.Client().Do(req)
		require.NoError(t, err)
		require.NoError(t, res.Body.Close())
		assert.Equal(t, http.StatusMethodNotAllowed, res.StatusCode)
		assert.Zero(t, upstreamCalls.Load())

		req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+tc.endpoint, nil)
		require.NoError(t, err)
		res, err = srv.Client().Do(req)
		require.NoError(t, err)
		body, err = io.ReadAll(res.Body)
		require.NoError(t, res.Body.Close())
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, res.StatusCode)
		assert.Equal(t, "application/json", res.Header.Get("Content-Type"))
		assert.NotEmpty(t, body)
		assert.Equal(t, tc.wantCalls, upstreamCalls.Load())
	}
	assert.Empty(t, logBuf.String())
}
