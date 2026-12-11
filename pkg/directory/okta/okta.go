// Package okta contains the Okta directory provider.
package okta

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"time"

	"github.com/okta/okta-sdk-golang/v9/okta"
)

// errors
var (
	ErrInvalidURL = errors.New("okta: invalid URL")
)

func listAllGroups(
	ctx context.Context,
	client *okta.APIClient,
	batchSize int,
) ([]okta.Group, error) {
	groups, err := listAll(ctx, func(ctx context.Context, after string) ([]okta.Group, *okta.APIResponse, error) {
		req := client.GroupAPI.ListGroups(ctx).Limit(toLimit(batchSize))
		if after != "" {
			req = req.After(after)
		}
		return req.Execute()
	})
	if err != nil {
		return nil, fmt.Errorf("error listing all groups: %w", err)
	}

	return groups, nil
}

func listChangedGroups(
	ctx context.Context,
	client *okta.APIClient,
	lastUpdated, lastMembershipUpdated time.Time,
	batchSize int,
) ([]okta.Group, error) {
	filter := fmt.Sprintf(`lastUpdated gt "%s" or lastMembershipUpdated gt "%s"`,
		lastUpdated.UTC().Format(filterDateFormat),
		lastMembershipUpdated.UTC().Format(filterDateFormat))

	groups, err := listAll(ctx, func(ctx context.Context, after string) ([]okta.Group, *okta.APIResponse, error) {
		req := client.GroupAPI.ListGroups(ctx).Limit(toLimit(batchSize)).Filter(filter)
		if after != "" {
			req = req.After(after)
		}
		return req.Execute()
	})
	if err != nil {
		return nil, fmt.Errorf("error listing changed groups: %w", err)
	}

	return groups, nil
}

func listGroupUsers(
	ctx context.Context,
	client *okta.APIClient,
	groupID string,
	batchSize int,
) ([]okta.User, error) {
	users, err := listAll(ctx, func(ctx context.Context, after string) ([]okta.User, *okta.APIResponse, error) {
		req := client.GroupAPI.ListGroupUsers(ctx, groupID).Limit(toLimit(batchSize))
		if after != "" {
			req = req.After(after)
		}
		return req.Execute()
	})
	if err != nil {
		return nil, fmt.Errorf("error listing group users: %w", err)
	}

	return users, nil
}

// listAll pages through a list endpoint using the `after` cursor from the
// response's Link header. The SDK's own APIResponse.Next ignores the caller's
// context, so we re-issue the typed request instead.
func listAll[T any](
	ctx context.Context,
	f func(ctx context.Context, after string) ([]T, *okta.APIResponse, error),
) ([]T, error) {
	var all []T
	after := ""
	for {
		els, res, err := f(ctx, after)
		if err != nil {
			return nil, err
		}
		all = append(all, els...)

		if res == nil || !res.HasNextPage() {
			return all, nil
		}

		u, err := url.Parse(res.NextPage())
		if err != nil {
			return nil, fmt.Errorf("invalid next page link: %w", err)
		}
		next := u.Query().Get("after")
		if next == "" || next == after {
			return all, nil
		}
		after = next
	}
}

// toLimit converts a batch size to the SDK's int32 page limit.
func toLimit(batchSize int) int32 {
	return int32(min(max(batchSize, 1), math.MaxInt32))
}
