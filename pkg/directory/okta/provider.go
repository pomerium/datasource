package okta

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"sync"
	"time"

	"github.com/okta/okta-sdk-golang/v9/okta"
	"golang.org/x/exp/maps"

	"github.com/pomerium/datasource/pkg/directory"
)

// A Provider is an Okta user group directory provider.
type Provider struct {
	cfg *config

	mu           sync.Mutex
	groups       map[string]okta.Group
	groupMembers map[string][]okta.User
}

// New creates a new Provider.
func New(options ...Option) *Provider {
	return &Provider{
		cfg: getConfig(options...),

		groups:       make(map[string]okta.Group),
		groupMembers: make(map[string][]okta.User),
	}
}

// GetDirectory gets the full directory information for Okta.
func (p *Provider) GetDirectory(ctx context.Context) ([]directory.Group, []directory.User, error) {
	oktaCfg, err := okta.NewConfiguration(
		append([]okta.ConfigSetter{
			okta.WithHttpClientPtr(p.cfg.getHTTPClient()),
			okta.WithOrgUrl(p.cfg.url),
			okta.WithToken(p.cfg.apiKey),
		}, p.cfg.oktaOptions...)...)
	if err != nil {
		return nil, nil, fmt.Errorf("error creating okta client: %w", err)
	}
	// The SDK sets Host from url.Hostname(), which drops any port.
	if u, err := url.Parse(oktaCfg.Okta.Client.OrgUrl); err == nil && u.Host != "" {
		oktaCfg.Host = u.Host
	}
	client := okta.NewAPIClient(oktaCfg)

	p.mu.Lock()
	defer p.mu.Unlock()

	err = p.sync(ctx, client)
	if err != nil {
		return nil, nil, err
	}

	var groups []directory.Group
	userLookup := map[string]directory.User{}
	for _, g := range p.groups {
		groupID := g.GetId()
		groups = append(groups, directory.Group{
			ID:   groupID,
			Name: getGroupName(g),
		})
		for _, u := range p.groupMembers[groupID] {
			userID := u.GetId()
			du := userLookup[userID]
			du.DisplayName = getUserDisplayName(u)
			du.Email = getUserEmail(u)
			du.GroupIDs = append(du.GroupIDs, groupID)
			sort.Strings(du.GroupIDs)
			du.ID = userID
			userLookup[userID] = du
		}
	}

	users := maps.Values(userLookup)

	// sort groups and users
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].ID < groups[j].ID
	})
	sort.Slice(users, func(i, j int) bool {
		return users[i].ID < users[j].ID
	})
	return groups, users, nil
}

func (p *Provider) sync(ctx context.Context, client *okta.APIClient) error {
	var lastMembershipUpdated, lastUpdated time.Time
	for _, g := range p.groups {
		if g.LastMembershipUpdated != nil && g.LastMembershipUpdated.After(lastMembershipUpdated) {
			lastMembershipUpdated = *g.LastMembershipUpdated
		}
		if g.LastUpdated != nil && g.LastUpdated.After(lastUpdated) {
			lastUpdated = *g.LastUpdated
		}
	}

	var changedGroups []okta.Group
	if lastMembershipUpdated.IsZero() || lastUpdated.IsZero() {
		// full sync
		clear(p.groups)
		clear(p.groupMembers)

		var err error
		changedGroups, err = listAllGroups(ctx, client, p.cfg.batchSize)
		if err != nil {
			return err
		}
	} else {
		// sync changes
		var err error
		changedGroups, err = listChangedGroups(ctx, client, lastUpdated, lastMembershipUpdated, p.cfg.batchSize)
		if err != nil {
			return err
		}
	}

	err := p.syncGroups(ctx, client, changedGroups)
	if err != nil {
		return err
	}

	return nil
}

func (p *Provider) syncGroups(ctx context.Context, client *okta.APIClient, groups []okta.Group) error {
	for _, g := range groups {
		groupID := g.GetId()
		p.groups[groupID] = g

		users, err := listGroupUsers(ctx, client, groupID, p.cfg.batchSize)
		if err != nil {
			return err
		}
		p.groupMembers[groupID] = users
	}

	return nil
}

func getGroupName(group okta.Group) string {
	if group.Profile == nil {
		return ""
	}

	// GroupProfile is an anyOf; the SDK decodes into whichever variant matches
	// first, so check both.
	if p := group.Profile.OktaUserGroupProfile; p != nil && p.Name != nil {
		return *p.Name
	}
	if p := group.Profile.OktaActiveDirectoryGroupProfile; p != nil && p.Name != nil {
		return *p.Name
	}
	return ""
}

func getUserDisplayName(user okta.User) string {
	if user.Profile == nil {
		return ""
	}

	return user.Profile.GetFirstName() + " " + user.Profile.GetLastName()
}

func getUserEmail(user okta.User) string {
	if user.Profile == nil {
		return ""
	}

	return user.Profile.GetEmail()
}
