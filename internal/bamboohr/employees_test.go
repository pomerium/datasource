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
	"testing"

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

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("unexpected upstream request")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(upstream.Close)

	base, err := url.Parse(upstream.URL)
	require.NoError(t, err)

	var logBuf bytes.Buffer
	h := bamboohr.NewServer(
		bamboohr.EmployeeRequest{Auth: bamboohr.Auth{BaseURL: base, Subdomain: "test"}},
		upstream.Client(),
		zerolog.New(&logBuf),
	)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	for _, endpoint := range []string{"/employees/all", "/employees/available"} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodHead, srv.URL+endpoint, nil)
		require.NoError(t, err)
		res, err := srv.Client().Do(req)
		require.NoError(t, err)
		body, err := io.ReadAll(res.Body)
		require.NoError(t, res.Body.Close())
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, res.StatusCode)
		assert.Equal(t, "application/json", res.Header.Get("Content-Type"))
		assert.Empty(t, body)

		req, err = http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+endpoint, nil)
		require.NoError(t, err)
		res, err = srv.Client().Do(req)
		require.NoError(t, err)
		require.NoError(t, res.Body.Close())
		assert.Equal(t, http.StatusMethodNotAllowed, res.StatusCode)
	}
	assert.Empty(t, logBuf.String())
}
