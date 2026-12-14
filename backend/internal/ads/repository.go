package ads

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	// ErrMissing indicates an Ads record is unavailable in the project.
	ErrMissing = errors.New("ads record not found")
	// ErrBusy indicates the campaign needs reconciliation or an operation is active.
	ErrBusy = errors.New("campaign operation already in progress or outcome requires review")
)

// Scope identifies the authorized workspace, project and current operator.
type Scope struct{ Organization, Project, User string }

// Connection binds a project to the selected Google advertiser and OAuth grant.
type Connection struct {
	Account
	Provider  string `json:"provider"`
	ManagerID string `json:"managerId,omitempty"`
	Owner     string `json:"-"`
	Grant     string `json:"-"`
}

// Campaign holds the local draft and its last confirmed provider state.
type Campaign struct {
	ID         string    `json:"id"`
	Provider   string    `json:"provider"`
	Customer   string    `json:"customerId"`
	ProviderID string    `json:"providerId,omitempty"`
	State      string    `json:"state"`
	Draft      Draft     `json:"draft"`
	CreatedAt  time.Time `json:"createdAt"`
}

// Repository persists Google Ads connections, campaigns and reports.
type Repository struct{ DB *pgxpool.Pool }

// Connection loads the Ads account selected for this project.
func (r Repository) Connection(ctx context.Context, scope Scope, provider string) (Connection, error) {
	var c Connection
	err := r.DB.QueryRow(ctx, `SELECT provider, customer_id, currency, time_zone, test_account, user_id, grant_id, manager_id
		FROM go_ads_connections WHERE project_id=$1 AND organization_id=$2 AND provider=$3`, scope.Project, scope.Organization, provider).
		Scan(&c.Provider, &c.ID, &c.Currency, &c.TimeZone, &c.Test, &c.Owner, &c.Grant, &c.ManagerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Connection{}, ErrMissing
	}
	return c, err
}

// Connect sets or reconnects the OAuth grant for the same advertiser account.
// maxAccounts (0 = no limit) is how many distinct ad accounts the workspace
// may have connected; the add-on row is locked so two connects at once cannot
// both pass.
func (r Repository) Connect(ctx context.Context, scope Scope, provider string, account Account, grant, manager string, maxAccounts int) error {
	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	if maxAccounts > 0 {
		if _, err := readAccess(ctx, tx, scope.Organization, true); err != nil {
			return err
		}
		var others int
		if err := tx.QueryRow(ctx, `SELECT count(DISTINCT (provider, customer_id)) FROM go_ads_connections
			WHERE organization_id=$1 AND (provider, customer_id) <> ($2, $3)`, scope.Organization, provider, account.ID).Scan(&others); err != nil {
			return err
		}
		if others+1 > maxAccounts {
			return LimitError(fmt.Sprintf("Your Uplumo Ads tier allows %d connected ad account(s). Buy a bigger tier to connect another.", maxAccounts))
		}
	}
	result, err := tx.Exec(ctx, `
		INSERT INTO go_ads_connections (project_id,provider,organization_id,user_id,grant_id,customer_id,currency,time_zone,test_account,manager_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT(project_id,provider) DO UPDATE SET user_id=excluded.user_id,grant_id=excluded.grant_id,manager_id=excluded.manager_id
		WHERE go_ads_connections.organization_id=excluded.organization_id
		  AND go_ads_connections.customer_id=excluded.customer_id
	`, scope.Project, provider, scope.Organization, scope.User, grant, account.ID, account.Currency, account.TimeZone, account.Test, manager)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return ErrBusy
	}
	return tx.Commit(ctx)
}

// Grants lists the OAuth grants owned by the signed-in operator.
func (r Repository) Grants(ctx context.Context, user string) ([]string, error) {
	rows, err := r.DB.Query(ctx, `SELECT account_id FROM account WHERE user_id=$1 AND provider_id='google-ads' ORDER BY updated_at DESC LIMIT 30`, user)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// Domain loads the verified project context for checking a landing page.
func (r Repository) Domain(ctx context.Context, scope Scope) (string, error) {
	var domain string
	err := r.DB.QueryRow(ctx, `SELECT coalesce(domain,'') FROM projects WHERE id=$1 AND organization_id=$2`, scope.Project, scope.Organization).Scan(&domain)
	return domain, err
}

const campaignFields = `id,provider,customer_id,coalesce(provider_id,''),state,draft,created_at`

func scanCampaign(row interface{ Scan(...any) error }) (Campaign, error) {
	var c Campaign
	err := row.Scan(&c.ID, &c.Provider, &c.Customer, &c.ProviderID, &c.State, &c.Draft, &c.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Campaign{}, ErrMissing
	}
	return c, err
}

// Campaigns lists project campaigns in reverse chronological order by cursor.
func (r Repository) Campaigns(ctx context.Context, scope Scope, after string) ([]Campaign, string, error) {
	const pageSize = 40
	rows, err := r.DB.Query(ctx, `SELECT `+campaignFields+` FROM go_ads_campaigns WHERE project_id=$1 AND organization_id=$2
		AND ($3='' OR (created_at,id) < (SELECT created_at,id FROM go_ads_campaigns WHERE project_id=$1 AND organization_id=$2 AND id=$3))
		ORDER BY created_at DESC,id DESC LIMIT $4`, scope.Project, scope.Organization, after, pageSize+1)
	if err != nil {
		return nil, "", err
	}
	campaigns, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Campaign, error) { return scanCampaign(row) })
	if err != nil {
		return nil, "", err
	}
	if len(campaigns) > pageSize {
		return campaigns[:pageSize], campaigns[pageSize-1].ID, nil
	}
	return campaigns, "", nil
}

func (r Repository) campaign(ctx context.Context, scope Scope, id string) (Campaign, error) {
	return scanCampaign(r.DB.QueryRow(ctx, `SELECT `+campaignFields+` FROM go_ads_campaigns WHERE project_id=$1 AND organization_id=$2 AND id=$3`, scope.Project, scope.Organization, id))
}

// SaveDraft creates a local draft with no Google Ads side effects.
func (r Repository) SaveDraft(ctx context.Context, scope Scope, provider, customer string, draft Draft) (Campaign, error) {
	data, err := json.Marshal(draft)
	if err != nil {
		return Campaign{}, err
	}
	return scanCampaign(r.DB.QueryRow(ctx, `INSERT INTO go_ads_campaigns (id,provider,project_id,organization_id,customer_id,draft,state)
		VALUES ($1,$6,$2,$3,$4,$5,'draft') RETURNING `+campaignFields, rand.Text(), scope.Project, scope.Organization, customer, data, provider))
}

// EditDraft replaces the settings of a draft Google has yet to create.
func (r Repository) EditDraft(ctx context.Context, scope Scope, id, customer string, draft Draft) (Campaign, error) {
	data, err := json.Marshal(draft)
	if err != nil {
		return Campaign{}, err
	}
	c, err := scanCampaign(r.DB.QueryRow(ctx, `UPDATE go_ads_campaigns SET draft=$5,state='draft',updated_at=now()
		WHERE project_id=$1 AND organization_id=$2 AND id=$3 AND customer_id=$4 AND provider_id IS NULL
		AND state IN ('draft','rejected') RETURNING `+campaignFields, scope.Project, scope.Organization, id, customer, data))
	if errors.Is(err, ErrMissing) {
		return Campaign{}, ErrBusy
	}
	return c, err
}

// Claim reserves one campaign state transition before contacting Google.
func (r Repository) Claim(ctx context.Context, scope Scope, id, state, expected string) (Campaign, error) {
	c, err := scanCampaign(r.DB.QueryRow(ctx, `WITH active_project AS (
		SELECT id FROM projects WHERE id=$1 AND organization_id=$2 AND archived_at IS NULL FOR UPDATE
	) UPDATE go_ads_campaigns SET state=$4,updated_at=now()
		WHERE project_id=$1 AND organization_id=$2 AND id=$3 AND state=$5 AND EXISTS(SELECT 1 FROM active_project) AND
		(($4='submitting' AND state IN ('draft','rejected') AND provider_id IS NULL)
		OR ($4='updating' AND state IN ('paused','enabled') AND provider_id IS NOT NULL))
		RETURNING `+campaignFields, scope.Project, scope.Organization, id, state, expected))
	if errors.Is(err, ErrMissing) {
		return Campaign{}, ErrBusy
	}
	return c, err
}

// Finish saves the provider outcome and its audit event together.
func (r Repository) Finish(ctx context.Context, scope Scope, id, from, to, provider, action string) error {
	// The outbound request may finish just after the browser disconnects.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	result, err := r.DB.Exec(ctx, `WITH changed AS (
		UPDATE go_ads_campaigns SET state=$5,updated_at=now(),provider_id=coalesce(nullif($6,''),provider_id)
		WHERE project_id=$1 AND organization_id=$2 AND id=$3 AND state=$4 RETURNING id
	) INSERT INTO go_ads_changes (campaign_id,actor,action)
		SELECT id,$7,$8 FROM changed`, scope.Project, scope.Organization, id, from, to, provider, scope.User, action)
	if err != nil {
		return fmt.Errorf("record Google Ads outcome: %w", err)
	}
	if result.RowsAffected() != 1 {
		return ErrBusy
	}
	return nil
}
