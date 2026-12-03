package audit

import (
	"context"
	"crypto/rand"
	"os"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/database"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
)

// TestGenerateToken verifies tokens are random and only their sha256 is kept.
func TestGenerateToken(t *testing.T) {
	plaintext1, hash1, err := generateToken()
	if err != nil {
		t.Fatalf("generateToken error: %v", err)
	}
	plaintext2, hash2, err := generateToken()
	if err != nil {
		t.Fatalf("generateToken error: %v", err)
	}
	if plaintext1 == plaintext2 || hash1 == hash2 {
		t.Error("two tokens are identical, should be different")
	}
	if len(plaintext1) < 40 {
		t.Errorf("token length = %d, want at least 40 characters (32 random bytes)", len(plaintext1))
	}
	if len(hash1) != 64 || hash1 == plaintext1 {
		t.Errorf("hash = %q, want a 64-char sha256 hex that is not the token", hash1)
	}
	if hash1 != SHA256Hex(plaintext1) {
		t.Error("hash is not the sha256 of the token, the public route could not find it")
	}
}

// TestShareStoreScopesByProjectAndAudit runs the real SQL: another project
// can neither list nor revoke a link, and expired or revoked links do not
// resolve from their token.
func TestShareStoreScopesByProjectAndAudit(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL required")
		}
		t.Skip("TEST_DATABASE_URL required")
	}
	ctx := t.Context()
	db, err := pgdb.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err = database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	org, projA, projB := "org-"+rand.Text(), "project-"+rand.Text(), "project-"+rand.Text()
	auditA, auditB := "audit-"+rand.Text(), "audit-"+rand.Text()
	t.Cleanup(func() {
		if _, err := db.Exec(context.Background(), `DELETE FROM organization WHERE id=$1`, org); err != nil {
			t.Error(err)
		}
	})
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO organization(id,name,slug,created_at) VALUES($1,'Shares',$1,now())`, []any{org}},
		{`INSERT INTO projects(id,organization_id,name) VALUES($1,$2,'A'),($3,$2,'B')`, []any{projA, org, projB}},
		{`INSERT INTO go_audits(id,project_id,started_by_user_id,start_url,status) VALUES($1,$2,'user-1','https://example.com','completed'),($3,$4,'user-1','https://example.org','completed')`, []any{auditA, projA, auditB, projB}},
	} {
		if _, err = db.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}

	now := time.Now()
	store := NewShareStore(db, func() time.Time { return now })
	token, record, err := store.CreateShare(ctx, org, projA, auditA, RoleSEO, 30, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := store.GetShareByToken(ctx, SHA256Hex(token)); err != nil || got == nil || got.AuditID != auditA || got.Role != RoleSEO {
		t.Fatalf("lookup = %+v, %v", got, err)
	}
	if got, err := store.GetShareByToken(ctx, SHA256Hex(token+"x")); err != nil || got != nil {
		t.Fatalf("wrong token resolved: %+v, %v", got, err)
	}

	if list, err := store.ListSharesForAudit(ctx, projB, auditA); err != nil || len(list) != 0 {
		t.Fatalf("other project listed %d shares, err %v", len(list), err)
	}
	if list, err := store.ListSharesForAudit(ctx, projA, auditB); err != nil || len(list) != 0 {
		t.Fatalf("other audit listed %d shares, err %v", len(list), err)
	}
	if revoked, err := store.RevokeShare(ctx, projB, auditA, record.ID); err != nil || revoked {
		t.Fatalf("other project revoked the share: %v, %v", revoked, err)
	}
	if revoked, err := store.RevokeShare(ctx, projA, auditB, record.ID); err != nil || revoked {
		t.Fatalf("other audit revoked the share: %v, %v", revoked, err)
	}
	if got, _ := store.GetShareByToken(ctx, SHA256Hex(token)); got == nil {
		t.Fatal("share stopped working after foreign revoke attempts")
	}

	expired := NewShareStore(db, func() time.Time { return now.AddDate(0, 0, 31) })
	if got, err := expired.GetShareByToken(ctx, SHA256Hex(token)); err != nil || got != nil {
		t.Fatalf("expired share resolved: %+v, %v", got, err)
	}
	if list, err := store.ListSharesForAudit(ctx, projA, auditA); err != nil || len(list) != 1 {
		t.Fatalf("live share listed %d, err %v, want 1", len(list), err)
	}
	if list, err := expired.ListSharesForAudit(ctx, projA, auditA); err != nil || len(list) != 0 {
		t.Fatalf("expired share listed %d, err %v, want 0", len(list), err)
	}

	if revoked, err := store.RevokeShare(ctx, projA, auditA, record.ID); err != nil || !revoked {
		t.Fatalf("owner revoke = %v, %v", revoked, err)
	}
	if got, err := store.GetShareByToken(ctx, SHA256Hex(token)); err != nil || got != nil {
		t.Fatalf("revoked share resolved: %+v, %v", got, err)
	}
	if list, _ := store.ListSharesForAudit(ctx, projA, auditA); len(list) != 0 {
		t.Fatalf("revoked share still listed: %d", len(list))
	}
}
