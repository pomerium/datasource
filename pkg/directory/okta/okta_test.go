package okta

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/okta/okta-sdk-golang/v9/okta"
	"github.com/stretchr/testify/assert"

	"github.com/pomerium/datasource/pkg/directory"
)

type M = map[string]any

func newMockOkta(userEmailToGroups map[string][]string) http.Handler {
	getAllGroups := func() map[string]struct{} {
		allGroups := map[string]struct{}{}
		for _, groups := range userEmailToGroups {
			for _, group := range groups {
				allGroups[group] = struct{}{}
			}
		}
		return allGroups
	}

	mux := http.NewServeMux()
	mux.HandleFunc(http.MethodGet+" /api/v1/groups", func(w http.ResponseWriter, r *http.Request) {
		lastUpdated := strings.Contains(r.URL.Query().Get("filter"), "lastUpdated ")
		var groups []string
		for group := range getAllGroups() {
			if lastUpdated && group != "user-updated" {
				continue
			}
			if !lastUpdated && group == "user-updated" {
				continue
			}
			groups = append(groups, group)
		}
		sort.Strings(groups)

		var result []M
		for i := range groups {
			result = append(result, M{
				"id": groups[i],
				"profile": M{
					"name": groups[i] + "-name",
				},
				"lastUpdated":           time.Now().UTC().Format(filterDateFormat),
				"lastMembershipUpdated": time.Now().UTC().Format(filterDateFormat),
			})
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	})
	mux.HandleFunc(http.MethodGet+" /api/v1/groups/{group}/users", func(w http.ResponseWriter, r *http.Request) {
		group := r.PathValue("group")

		if _, ok := getAllGroups()[group]; !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{
				"errorCode": "E0000007",
				"errorSummary": "Not found: {0}",
				"errorLink": E0000007,
				"errorId": "sampleE7p0NECLNnSN5z_xLNT",
				"errorCauses": []
			}`))
			return
		}

		var result []M
		for email, groups := range userEmailToGroups {
			for _, g := range groups {
				if group == g {
					result = append(result, M{
						"id": email,
						"profile": M{
							"email":     email,
							"firstName": "first",
							"lastName":  "last",
						},
					})
				}
			}
		}
		sort.Slice(result, func(i, j int) bool {
			return result[i]["id"].(string) < result[j]["id"].(string)
		})
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	})
	mux.HandleFunc(http.MethodGet+" /api/v1/users/{user_id}/groups", func(w http.ResponseWriter, r *http.Request) {
		var groups []any
		for _, nm := range userEmailToGroups[r.PathValue("user_id")] {
			obj := map[string]any{
				"id": nm,
				"profile": map[string]any{
					"name": nm,
				},
			}
			groups = append(groups, obj)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(groups)
	})
	mux.HandleFunc(http.MethodGet+" /api/v1/users/{user_id}", func(w http.ResponseWriter, r *http.Request) {
		user := map[string]any{
			"id": r.PathValue("user_id"),
			"profile": map[string]any{
				"email":     r.PathValue("user_id"),
				"firstName": "first",
				"lastName":  "last",
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(user)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "SSWS APITOKEN" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func TestProvider_GetDirectory(t *testing.T) {
	t.Parallel()

	var mockOkta http.Handler
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mockOkta.ServeHTTP(w, r)
	}))
	defer srv.Close()
	mockOkta = newMockOkta(map[string][]string{
		"a@example.com": {"user", "admin"},
		"b@example.com": {"user", "test"},
		"c@example.com": {"user"},
	})

	p := New(
		WithAPIKey("APITOKEN"),
		WithOktaOptions(okta.WithTestingDisableHttpsCheck(true)),
		WithURL(srv.URL),
	)
	groups, users, err := p.GetDirectory(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, []directory.User{
		{
			ID:          "a@example.com",
			GroupIDs:    []string{"admin", "user"},
			DisplayName: "first last",
			Email:       "a@example.com",
		},
		{
			ID:          "b@example.com",
			GroupIDs:    []string{"test", "user"},
			DisplayName: "first last",
			Email:       "b@example.com",
		},
		{
			ID:          "c@example.com",
			GroupIDs:    []string{"user"},
			DisplayName: "first last",
			Email:       "c@example.com",
		},
	}, users)
	assert.Len(t, groups, 3)
}

func TestProvider_UserGroupsQueryUpdated(t *testing.T) {
	t.Parallel()

	var mockOkta http.Handler
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mockOkta.ServeHTTP(w, r)
	}))
	defer srv.Close()
	userEmailToGroups := map[string][]string{
		"a@example.com":       {"user", "admin"},
		"b@example.com":       {"user", "test"},
		"c@example.com":       {"user"},
		"updated@example.com": {"user-updated"},
	}
	mockOkta = newMockOkta(userEmailToGroups)

	p := New(
		WithAPIKey("APITOKEN"),
		WithOktaOptions(okta.WithTestingDisableHttpsCheck(true)),
		WithURL(srv.URL),
	)
	groups, users, err := p.GetDirectory(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, []directory.User{
		{
			ID:          "a@example.com",
			GroupIDs:    []string{"admin", "user"},
			DisplayName: "first last",
			Email:       "a@example.com",
		},
		{
			ID:          "b@example.com",
			GroupIDs:    []string{"test", "user"},
			DisplayName: "first last",
			Email:       "b@example.com",
		},
		{
			ID:          "c@example.com",
			GroupIDs:    []string{"user"},
			DisplayName: "first last",
			Email:       "c@example.com",
		},
	}, users)
	assert.Len(t, groups, 3)

	groups, users, err = p.GetDirectory(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, []directory.User{
		{
			ID:          "a@example.com",
			GroupIDs:    []string{"admin", "user"},
			DisplayName: "first last",
			Email:       "a@example.com",
		},
		{
			ID:          "b@example.com",
			GroupIDs:    []string{"test", "user"},
			DisplayName: "first last",
			Email:       "b@example.com",
		},
		{
			ID:          "c@example.com",
			GroupIDs:    []string{"user"},
			DisplayName: "first last",
			Email:       "c@example.com",
		},
		{
			ID:          "updated@example.com",
			GroupIDs:    []string{"user-updated"},
			DisplayName: "first last",
			Email:       "updated@example.com",
		},
	}, users)
	assert.Len(t, groups, 4)
}
