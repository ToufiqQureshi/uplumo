package sitereport

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Saved layouts are shared by the whole workspace, so an agency designs a
// report once and uses it for every client project.
const (
	maxSavedLayouts     = 50
	maxLayoutNameChars  = 80
	uniqueViolationCode = "23505"
)

// SavedLayout is a named report design.
type SavedLayout struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Layout    Layout `json:"layout"`
	UpdatedAt string `json:"updatedAt"`
}

// LayoutStore keeps the workspace's saved report designs.
type LayoutStore struct{ DB *pgxpool.Pool }

// List returns the workspace's layouts, most recently changed first.
func (s LayoutStore) List(ctx context.Context, organizationID string) ([]SavedLayout, error) {
	rows, err := s.DB.Query(ctx, `SELECT id, name, layout, updated_at FROM go_report_layouts
		WHERE organization_id=$1 ORDER BY updated_at DESC, id`, organizationID)
	if err != nil {
		return nil, fmt.Errorf("list report layouts: %w", err)
	}
	defer rows.Close()
	out := []SavedLayout{}
	for rows.Next() {
		var item SavedLayout
		var raw []byte
		var updated time.Time
		if err := rows.Scan(&item.ID, &item.Name, &raw, &updated); err != nil {
			return nil, fmt.Errorf("read report layout: %w", err)
		}
		if err := json.Unmarshal(raw, &item.Layout); err != nil {
			return nil, fmt.Errorf("decode report layout %s: %w", item.ID, err)
		}
		item.UpdatedAt = updated.UTC().Format(time.RFC3339)
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate report layouts: %w", err)
	}
	return out, nil
}

// Save creates a layout, or replaces one of the workspace's own by id.
func (s LayoutStore) Save(ctx context.Context, organizationID, userID string, in SavedLayout) (SavedLayout, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > maxLayoutNameChars {
		return SavedLayout{}, invalid(fmt.Sprintf("Template names need 1 to %d characters.", maxLayoutNameChars))
	}
	layout, err := normalizeLayout(in.Layout)
	if err != nil {
		return SavedLayout{}, err
	}
	raw, err := json.Marshal(layout)
	if err != nil {
		return SavedLayout{}, fmt.Errorf("encode report layout: %w", err)
	}
	var updated time.Time
	if in.ID == "" {
		in.ID = "layout-" + rand.Text()
		// The count check and insert run in one statement, so two saves at
		// once cannot pass the limit together by more than a row.
		err = s.DB.QueryRow(ctx, `INSERT INTO go_report_layouts (id, organization_id, name, layout, created_by_user_id)
			SELECT $1, $2, $3, $4, $5 WHERE (SELECT count(*) FROM go_report_layouts WHERE organization_id=$2) < $6
			RETURNING updated_at`, in.ID, organizationID, in.Name, raw, userID, maxSavedLayouts).Scan(&updated)
		if errors.Is(err, pgx.ErrNoRows) {
			return SavedLayout{}, invalid(fmt.Sprintf("A workspace can keep up to %d report templates. Delete one first.", maxSavedLayouts))
		}
	} else {
		err = s.DB.QueryRow(ctx, `UPDATE go_report_layouts SET name=$3, layout=$4, updated_at=now()
			WHERE id=$1 AND organization_id=$2 RETURNING updated_at`, in.ID, organizationID, in.Name, raw).Scan(&updated)
		if errors.Is(err, pgx.ErrNoRows) {
			return SavedLayout{}, &Error{Code: "layout_not_found", Message: "That report template no longer exists."}
		}
	}
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == uniqueViolationCode {
		return SavedLayout{}, invalid("A report template with that name already exists.")
	}
	if err != nil {
		return SavedLayout{}, fmt.Errorf("save report layout: %w", err)
	}
	return SavedLayout{ID: in.ID, Name: in.Name, Layout: layout, UpdatedAt: updated.UTC().Format(time.RFC3339)}, nil
}

// Delete removes one of the workspace's layouts.
func (s LayoutStore) Delete(ctx context.Context, organizationID, id string) error {
	tag, err := s.DB.Exec(ctx, `DELETE FROM go_report_layouts WHERE id=$1 AND organization_id=$2`, id, organizationID)
	if err != nil {
		return fmt.Errorf("delete report layout: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return &Error{Code: "layout_not_found", Message: "That report template no longer exists."}
	}
	return nil
}
