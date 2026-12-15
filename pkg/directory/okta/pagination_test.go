package okta

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/okta/okta-sdk-golang/v9/okta"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListAllPagination(t *testing.T) {
	t.Parallel()

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		after := r.URL.Query().Get("after")
		var id, next string
		switch after {
		case "":
			id, next = "g1", "c1"
		case "c1":
			id, next = "g2", "c2"
		case "c2":
			id = "g3"
		default:
			http.Error(w, "bad cursor", http.StatusBadRequest)
			return
		}
		if next != "" {
			w.Header().Set("Link", fmt.Sprintf(`<%s/api/v1/groups?after=%s&limit=1>; rel="next"`, srv.URL, next))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]M{{"id": id, "profile": M{"name": id}}})
	}))
	defer srv.Close()

	p := New(
		WithAPIKey("APITOKEN"),
		WithOktaOptions(okta.WithTestingDisableHttpsCheck(true)),
		WithURL(srv.URL),
		WithBatchSize(1),
	)
	groups, _, err := p.GetDirectory(t.Context())
	require.NoError(t, err)
	var names []string
	for _, g := range groups {
		names = append(names, g.Name)
	}
	assert.Equal(t, []string{"g1", "g2", "g3"}, names)
}

func TestLoadDirectoryStateFromV2(t *testing.T) {
	t.Parallel()

	// state as persisted by the okta-sdk-golang v2 based provider
	const v2State = `{"groups":{"g1":{"_embedded":null,"_links":null,"created":"2024-01-01T00:00:00Z","id":"g1","lastMembershipUpdated":"2024-01-02T00:00:00Z","lastUpdated":"2024-01-03T00:00:00Z","objectClass":["okta:user_group"],"profile":{"name":"Group One","description":"desc"},"type":"OKTA_GROUP"}},` +
		`"groupMembers":{"g1":[{"_embedded":null,"_links":null,"activated":null,"created":"2024-01-01T00:00:00Z","credentials":null,"id":"u1","lastLogin":null,"lastUpdated":"2024-01-01T00:00:00Z","passwordChanged":null,"profile":{"email":"u1@example.com","firstName":"First","lastName":"Last","login":"u1@example.com"},"status":"ACTIVE","statusChanged":null,"transitioningToStatus":"","type":null}]}}`

	p := New()
	require.NoError(t, p.LoadDirectoryState(t.Context(), strings.NewReader(v2State)))

	g := p.groups["g1"]
	assert.Equal(t, "Group One", getGroupName(g))
	assert.Equal(t, "2024-01-02T00:00:00Z", g.LastMembershipUpdated.UTC().Format("2006-01-02T15:04:05Z"))
	u := p.groupMembers["g1"][0]
	assert.Equal(t, "u1", u.GetId())
	assert.Equal(t, "u1@example.com", getUserEmail(u))
	assert.Equal(t, "First Last", getUserDisplayName(u))
}
