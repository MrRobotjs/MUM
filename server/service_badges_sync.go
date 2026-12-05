package main

import (
	"context"
	"database/sql"
)

// Badge kinds a server can report about one of its accounts.
var serviceBadgeKinds = []string{"downloads", "home_user", "shares_back", "server_owner"}

type badgeChange struct {
	Service string `json:"service_uuid"`
	Badge   string `json:"badge"`
	Added   bool   `json:"added"`
}

// reportedBadges are the badge facts a sync reported for one account. A badge
// missing from the map was not reported and stays as it was.
func reportedBadges(serverType string, account ProviderUser) map[string]bool {
	reported := map[string]bool{}
	if account.Access != nil && account.Access.DownloadsKnown && supportsDownloadLabels(serverType) {
		reported["downloads"] = account.Access.AllowDownloads
	}
	if account.Relationship != nil {
		reported["home_user"] = account.Relationship.Home
		reported["shares_back"] = account.Relationship.SharesBack
	}
	if owner := moduleDefinition(serverType).OwnerAccountID; owner != "" && account.ID != "" {
		reported["server_owner"] = account.ID == owner
	}
	return reported
}

// reconcileServiceBadges gives one synced account exactly the badges its
// server reported.
func reconcileServiceBadges(ctx context.Context, tx *sql.Tx, serverType, service string, account ProviderUser) ([]badgeChange, error) {
	reported := reportedBadges(serverType, account)
	var changes []badgeChange
	for _, badge := range serviceBadgeKinds {
		want, ok := reported[badge]
		if !ok {
			continue
		}
		statement := "DELETE FROM service_account_badges WHERE service_uuid=? AND badge=?"
		if want {
			statement = "INSERT INTO service_account_badges(service_uuid,badge) VALUES(?,?) ON CONFLICT DO NOTHING"
		}
		result, err := tx.ExecContext(ctx, statement, service, badge)
		if err != nil {
			return nil, err
		}
		if count, err := result.RowsAffected(); err != nil {
			return nil, err
		} else if count > 0 {
			changes = append(changes, badgeChange{Service: service, Badge: badge, Added: want})
		}
	}
	return changes, nil
}

func supportsDownloadLabels(provider string) bool {
	m, ok := findMediaModule(provider)
	return ok && m.Definition.DownloadLabels
}
