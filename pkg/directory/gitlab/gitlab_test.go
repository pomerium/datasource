package gitlab

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pomerium/datasource/pkg/directory"
)

type M = map[string]any

func newMockAPI(t *testing.T, _ *httptest.Server) http.Handler {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc(http.MethodGet+" /api/v4/groups", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]M{
			{"id": 1, "name": "Group 1"},
			{"id": 2, "name": "Group 2"},
		})
	})
	mux.HandleFunc(http.MethodGet+" /api/v4/groups/{group_name}/members", func(w http.ResponseWriter, r *http.Request) {
		members := map[string][]M{
			"1": {
				{"id": 11, "name": "User 1", "public_email": "user1@example.com"},
			},
			"2": {
				{"id": 12, "name": "User 2", "public_email": "user2@example.com"},
				{"id": 13, "name": "User 3", "public_email": "user3@example.com"},
			},
		}
		_ = json.NewEncoder(w).Encode(members[r.PathValue("group_name")])
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Private-Token") != "PRIVATE_TOKEN" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func Test(t *testing.T) {
	t.Parallel()

	var mockAPI http.Handler
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mockAPI.ServeHTTP(w, r)
	}))
	defer srv.Close()
	mockAPI = newMockAPI(t, srv)

	p := New(
		WithURL(mustParseURL(srv.URL)),
		WithPrivateToken("PRIVATE_TOKEN"),
	)
	groups, users, err := p.GetDirectory(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, []directory.Group{
		{ID: "1", Name: "Group 1"},
		{ID: "2", Name: "Group 2"},
	}, groups)
	assert.Equal(t, []directory.User{
		{ID: "11", GroupIDs: []string{"1"}, DisplayName: "User 1", Email: "user1@example.com"},
		{ID: "12", GroupIDs: []string{"2"}, DisplayName: "User 2", Email: "user2@example.com"},
		{ID: "13", GroupIDs: []string{"2"}, DisplayName: "User 3", Email: "user3@example.com"},
	}, users)
}

func mustParseURL(rawurl string) *url.URL {
	u, err := url.Parse(rawurl)
	if err != nil {
		panic(err)
	}
	return u
}
