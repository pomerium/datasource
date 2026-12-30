package zenefits_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mitchellh/mapstructure"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pomerium/datasource/internal/server"
	"github.com/pomerium/datasource/internal/zenefits"
)

func TestAPI(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	mux := http.NewServeMux()
	mux.HandleFunc(http.MethodGet+" /core/people", serveJSON("testdata/people.json"))
	mux.HandleFunc(http.MethodGet+" /time_off/vacation_requests", serveJSON("testdata/vacations.json"))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	base, err := url.Parse(srv.URL)
	require.NoError(t, err, srv.URL)

	client := server.NewDebugClient(http.DefaultClient, zerolog.New(os.Stdout))
	auth := zenefits.Auth{
		BaseURL: base,
	}

	t.Run("people", func(t *testing.T) {
		t.Parallel()

		resp, err := zenefits.GetEmployees(ctx, client, zenefits.PeopleRequest{Auth: auth})
		require.NoError(t, err, "get employees")

		var dst []map[string]any
		require.NoError(t, mapstructure.Decode(resp, &dst))
		_, err = json.Marshal(dst)
		require.NoError(t, err)
	})

	t.Run("vacations", func(t *testing.T) {
		t.Parallel()

		resp, err := zenefits.GetVacations(ctx, client, zenefits.VacationRequest{
			Auth:  auth,
			Start: time.Date(2002, 0o5, 0o6, 0, 0, 0, 0, time.UTC),
			End:   time.Date(2002, 0o5, 0o6, 0, 0, 0, 0, time.UTC),
		})
		require.NoError(t, err, "get vacations")
		_, there := resp["26455996"]
		assert.True(t, there)
	})
}

func TestNewServer(t *testing.T) {
	t.Parallel()

	var upstreamCalls atomic.Int32
	upstreamMux := http.NewServeMux()
	upstreamMux.HandleFunc(http.MethodGet+" /core/people", func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls.Add(1)
		serveJSON("testdata/people.json")(w, r)
	})
	upstream := httptest.NewServer(upstreamMux)
	t.Cleanup(upstream.Close)

	base, err := url.Parse(upstream.URL)
	require.NoError(t, err)

	var logBuf bytes.Buffer
	h := zenefits.NewServer(
		zenefits.PeopleRequest{Auth: zenefits.Auth{BaseURL: base}},
		upstream.Client(),
		zenefits.WithLogger(zerolog.New(&logBuf)),
	)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodHead, srv.URL+"/employees", nil)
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

	req, err = http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/employees", nil)
	require.NoError(t, err)
	res, err = srv.Client().Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	assert.Equal(t, http.StatusMethodNotAllowed, res.StatusCode)
	assert.Zero(t, upstreamCalls.Load())

	req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/employees", nil)
	require.NoError(t, err)
	res, err = srv.Client().Do(req)
	require.NoError(t, err)
	body, err = io.ReadAll(res.Body)
	require.NoError(t, res.Body.Close())
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.Equal(t, "application/json", res.Header.Get("Content-Type"))
	assert.NotEmpty(t, body)
	assert.Equal(t, int32(1), upstreamCalls.Load())
	assert.Empty(t, logBuf.String())
}

func serveJSON(p string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		data, err := os.ReadFile(p)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		_, _ = w.Write(data)
	}
}
