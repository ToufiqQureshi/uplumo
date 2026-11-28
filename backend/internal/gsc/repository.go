package gsc

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ErrConnectionNotFound means the project has no selected Search Console property.
var ErrConnectionNotFound = errors.New("search console connection not found")

type connectionRowQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// Connection is the property and grant selected for a project.
type Connection struct {
	SiteURL               string
	ConnectedByUserID     string
	GSCAccountID          *string
	ConnectedAccountEmail *string
}

// ConnectionReader loads only the organization-authorized project's mapping.
type ConnectionReader interface {
	GetByProjectID(context.Context, string, string) (Connection, error)
}

// ConnectionRepository reads the existing GA4-owned GSC mapping table.
type ConnectionRepository struct{ DB connectionRowQuerier }

// GetByProjectID loads the mapping only when the project belongs to the organization.
func (r ConnectionRepository) GetByProjectID(ctx context.Context, organizationID, projectID string) (Connection, error) {
	var c Connection
	err := r.DB.QueryRow(ctx, `SELECT g.site_url, g.connected_by_user_id, g.gsc_account_id, g.connected_account_email
		FROM gsc_connections AS g
		JOIN projects AS p ON p.id = g.project_id AND p.organization_id = g.organization_id
		WHERE g.project_id = $1 AND g.organization_id = $2`, projectID, organizationID).
		Scan(&c.SiteURL, &c.ConnectedByUserID, &c.GSCAccountID, &c.ConnectedAccountEmail)
	if errors.Is(err, pgx.ErrNoRows) {
		return Connection{}, ErrConnectionNotFound
	}
	if err != nil {
		return Connection{}, err
	}
	return c, nil
}

// GrantScope returns the OAuth scope saved with the user's Search Console grant
// (the one the connection uses), or "" when none is saved. It selects the same
// row the token service uses.
func (r ConnectionRepository) GrantScope(ctx context.Context, userID, accountID string) (string, error) {
	query := `SELECT COALESCE(scope, '') FROM account WHERE user_id=$1 AND provider_id='google-search-console'`
	args := []any{userID}
	if accountID != "" {
		query += ` AND account_id=$2`
		args = append(args, accountID)
	}
	query += ` ORDER BY id LIMIT 1`
	var scope string
	err := r.DB.QueryRow(ctx, query, args...).Scan(&scope)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read search console grant scope: %w", err)
	}
	return scope, nil
}
