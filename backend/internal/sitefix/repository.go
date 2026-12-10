package sitefix

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// historySize is how many recent fixes the screen lists.
const historySize = 50

// Repository stores connections and fixes. Every query is scoped by
// organization and project.
type Repository struct{ DB *pgxpool.Pool }

func (r Repository) projectExists(ctx context.Context, org, projectID string) error {
	var one int
	err := r.DB.QueryRow(ctx, `SELECT 1 FROM projects WHERE id = $1 AND organization_id = $2 AND archived_at IS NULL`, projectID, org).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("read project: %w", err)
	}
	return nil
}

func (r Repository) connection(ctx context.Context, org, projectID string) (Connection, error) {
	var c Connection
	err := r.DB.QueryRow(ctx, `SELECT project_id, organization_id, platform, site_id, site_name, site_url, secret_ciphertext, connected_by, created_at
		FROM go_site_fix_connections WHERE project_id = $1 AND organization_id = $2`, projectID, org).
		Scan(&c.ProjectID, &c.OrganizationID, &c.Platform, &c.SiteID, &c.SiteName, &c.SiteURL, &c.SecretCiphertext, &c.ConnectedBy, &c.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Connection{}, ErrNotConnected
	}
	if err != nil {
		return Connection{}, fmt.Errorf("read site connection: %w", err)
	}
	return c, nil
}

func (r Repository) saveConnection(ctx context.Context, c Connection) error {
	_, err := r.DB.Exec(ctx, `INSERT INTO go_site_fix_connections
		(project_id, organization_id, platform, site_id, site_name, site_url, secret_ciphertext, connected_by, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (project_id) DO UPDATE SET platform=$3, site_id=$4, site_name=$5, site_url=$6, secret_ciphertext=$7, connected_by=$8, created_at=$9
		WHERE go_site_fix_connections.organization_id = $2`,
		c.ProjectID, c.OrganizationID, c.Platform, c.SiteID, c.SiteName, c.SiteURL, c.SecretCiphertext, c.ConnectedBy, c.CreatedAt)
	if err != nil {
		return fmt.Errorf("save site connection: %w", err)
	}
	return nil
}

func (r Repository) deleteConnection(ctx context.Context, org, projectID string) error {
	if _, err := r.DB.Exec(ctx, `DELETE FROM go_site_fix_connections WHERE project_id = $1 AND organization_id = $2`, projectID, org); err != nil {
		return fmt.Errorf("delete site connection: %w", err)
	}
	return nil
}

// fixRow is a stored fix with the site it was made on.
type fixRow struct {
	Fix
	SiteID string
}

const fixColumns = `id, platform, site_id, page_id, page_path, field, old_value, new_value, status, applied_at, undone_at`

func scanFix(row pgx.Row) (fixRow, error) {
	var f fixRow
	err := row.Scan(&f.ID, &f.Platform, &f.SiteID, &f.PageID, &f.PagePath, &f.Field, &f.OldValue, &f.NewValue, &f.Status, &f.AppliedAt, &f.UndoneAt)
	return f, err
}

func (r Repository) history(ctx context.Context, org, projectID string) ([]Fix, error) {
	rows, err := r.DB.Query(ctx, `SELECT `+fixColumns+` FROM go_site_fixes
		WHERE organization_id = $1 AND project_id = $2 ORDER BY applied_at DESC, id LIMIT $3`, org, projectID, historySize)
	if err != nil {
		return nil, fmt.Errorf("list site fixes: %w", err)
	}
	defer rows.Close()
	out := []Fix{}
	for rows.Next() {
		f, err := scanFix(rows)
		if err != nil {
			return nil, fmt.Errorf("read site fix: %w", err)
		}
		out = append(out, f.Fix)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate site fixes: %w", err)
	}
	return out, nil
}

// lockPage serializes fixes to one page across server replicas for the life
// of tx, so two clicks cannot both read the same old value.
func lockPage(ctx context.Context, tx pgx.Tx, projectID, pageID string) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('sitefix:' || $1 || ':' || $2, 0))`, projectID, pageID); err != nil {
		return fmt.Errorf("lock page: %w", err)
	}
	return nil
}

func insertFix(ctx context.Context, tx pgx.Tx, org, projectID, userID string, f fixRow) error {
	_, err := tx.Exec(ctx, `INSERT INTO go_site_fixes
		(id, organization_id, project_id, platform, site_id, page_id, page_path, field, old_value, new_value, status, applied_by, applied_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		f.ID, org, projectID, f.Platform, f.SiteID, f.PageID, f.PagePath, f.Field, f.OldValue, f.NewValue, f.Status, userID, f.AppliedAt)
	if err != nil {
		return fmt.Errorf("record site fix: %w", err)
	}
	return nil
}

func markUndone(ctx context.Context, tx pgx.Tx, id string, at time.Time) error {
	if _, err := tx.Exec(ctx, `UPDATE go_site_fixes SET status = 'undone', undone_at = $2 WHERE id = $1`, id, at); err != nil {
		return fmt.Errorf("record undo: %w", err)
	}
	return nil
}

// replaceSecret stores a rotated token, only while the connection still
// holds the token it replaced (a reconnect in between wins).
func (r Repository) replaceSecret(ctx context.Context, org, projectID, old, next string) error {
	if _, err := r.DB.Exec(ctx, `UPDATE go_site_fix_connections SET secret_ciphertext = $4
		WHERE project_id = $1 AND organization_id = $2 AND secret_ciphertext = $3`, projectID, org, old, next); err != nil {
		return fmt.Errorf("store rotated site token: %w", err)
	}
	return nil
}
