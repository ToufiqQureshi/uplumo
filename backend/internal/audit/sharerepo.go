package audit

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/toufiqqureshi/uplumo/backend/internal/platform/ids"
)

// ShareRecord is one saved audit report share. The token itself is never
// stored, only its hash.
type ShareRecord struct {
	ID             string
	OrganizationID string
	ProjectID      string
	AuditID        string
	Role           Role
	TokenHash      string
	CreatedBy      string
	CreatedAt      time.Time
	ExpiresAt      time.Time
	RevokedAt      *time.Time
}

// ShareRepository persists share links. Every method that takes a project and
// audit scopes its query to them, so one workspace cannot read or revoke
// another's links.
type ShareRepository interface {
	// CreateShare stores a link and returns the plaintext token once.
	CreateShare(ctx context.Context, organizationID, projectID, auditID string, role Role, expiresInDays int, createdBy string) (string, ShareRecord, error)
	// GetShareByToken returns the live share for a token hash, or nil when the
	// token is unknown, expired or revoked.
	GetShareByToken(ctx context.Context, tokenHash string) (*ShareRecord, error)
	// ListSharesForAudit lists the audit's active links: not revoked, not expired.
	ListSharesForAudit(ctx context.Context, projectID, auditID string) ([]ShareRecord, error)
	// RevokeShare revokes one link of the audit; false means no such live link.
	RevokeShare(ctx context.Context, projectID, auditID, shareID string) (bool, error)
}

// ShareStore is the Postgres ShareRepository.
type ShareStore struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// NewShareStore creates a share store; now defaults to time.Now.
func NewShareStore(pool *pgxpool.Pool, now func() time.Time) *ShareStore {
	if now == nil {
		now = time.Now
	}
	return &ShareStore{pool: pool, now: now}
}

// generateToken creates a 32-byte token and returns the plaintext (for the
// link) and its sha256 hex hash (for storage).
func generateToken() (plaintext, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", fmt.Errorf("generate token: %w", err)
	}
	plaintext = base64.RawURLEncoding.EncodeToString(b)
	return plaintext, SHA256Hex(plaintext), nil
}

// CreateShare creates a share token for an audit report.
func (s *ShareStore) CreateShare(ctx context.Context, organizationID, projectID, auditID string, role Role, expiresInDays int, createdBy string) (string, ShareRecord, error) {
	plaintext, hash, err := generateToken()
	if err != nil {
		return "", ShareRecord{}, err
	}
	id, err := ids.New()
	if err != nil {
		return "", ShareRecord{}, err
	}
	now := s.now().UTC()
	record := ShareRecord{
		ID: id, OrganizationID: organizationID, ProjectID: projectID, AuditID: auditID, Role: role,
		TokenHash: hash, CreatedBy: createdBy, CreatedAt: now, ExpiresAt: now.AddDate(0, 0, expiresInDays),
	}
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO go_audit_report_shares (id, organization_id, project_id, audit_id, role, token_hash, created_by, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		record.ID, organizationID, projectID, auditID, string(role), hash, createdBy, record.CreatedAt, record.ExpiresAt); err != nil {
		return "", ShareRecord{}, fmt.Errorf("create share: %w", err)
	}
	return plaintext, record, nil
}

const shareColumns = `id, organization_id, project_id, audit_id, role, token_hash, created_by, created_at, expires_at, revoked_at`

func scanShare(row pgx.Row) (ShareRecord, error) {
	var share ShareRecord
	var role string
	err := row.Scan(&share.ID, &share.OrganizationID, &share.ProjectID, &share.AuditID, &role,
		&share.TokenHash, &share.CreatedBy, &share.CreatedAt, &share.ExpiresAt, &share.RevokedAt)
	share.Role = Role(role)
	return share, err
}

// GetShareByToken returns the share for a token hash while it is neither
// expired nor revoked; otherwise nil with no error.
func (s *ShareStore) GetShareByToken(ctx context.Context, tokenHash string) (*ShareRecord, error) {
	share, err := scanShare(s.pool.QueryRow(ctx, `SELECT `+shareColumns+` FROM go_audit_report_shares WHERE token_hash = $1`, tokenHash))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get share: %w", err)
	}
	if share.RevokedAt != nil || !s.now().Before(share.ExpiresAt) {
		return nil, nil
	}
	return &share, nil
}

// ListSharesForAudit lists the audit's active shares, newest first.
func (s *ShareStore) ListSharesForAudit(ctx context.Context, projectID, auditID string) ([]ShareRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+shareColumns+` FROM go_audit_report_shares
		WHERE project_id = $1 AND audit_id = $2 AND revoked_at IS NULL AND expires_at > $3
		ORDER BY created_at DESC`, projectID, auditID, s.now().UTC())
	if err != nil {
		return nil, fmt.Errorf("list shares: %w", err)
	}
	defer rows.Close()
	shares := []ShareRecord{}
	for rows.Next() {
		share, err := scanShare(rows)
		if err != nil {
			return nil, fmt.Errorf("scan share: %w", err)
		}
		shares = append(shares, share)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read shares: %w", err)
	}
	return shares, nil
}

// RevokeShare revokes one live share of the audit.
func (s *ShareStore) RevokeShare(ctx context.Context, projectID, auditID, shareID string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE go_audit_report_shares SET revoked_at = $1
		WHERE id = $2 AND project_id = $3 AND audit_id = $4 AND revoked_at IS NULL`,
		s.now().UTC(), shareID, projectID, auditID)
	if err != nil {
		return false, fmt.Errorf("revoke share: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}
