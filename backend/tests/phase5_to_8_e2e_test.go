package tests

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/integrations/storage"
	"crowdline/backend/internal/jobs"
	"crowdline/backend/internal/repositories"
	"crowdline/backend/internal/utils"
)

func TestPhase5To8DBInvariants_PostgreSQL(t *testing.T) {
	dsn := requireSafeTestDSN(t)
	ctx := context.Background()
	conn := openTestPGXConn(t, dsn)

	// 1. Audit log append-only enforcement (BEFORE UPDATE OR DELETE trigger, DEC-32)
	var auditID string
	err := conn.QueryRow(ctx, `
		INSERT INTO audit_logs (action, entity_type, details)
		VALUES ('TEST_APPEND_ONLY', 'commission_rule', '{"rate":"5.00"}'::jsonb)
		RETURNING id
	`).Scan(&auditID)
	if err != nil {
		t.Fatalf("insert audit_logs: %v", err)
	}

	_, err = conn.Exec(ctx, `UPDATE audit_logs SET action = 'TAMPERED' WHERE id = $1`, auditID)
	if err == nil {
		t.Fatal("expected trigger error on UPDATE audit_logs")
	}

	_, err = conn.Exec(ctx, `DELETE FROM audit_logs WHERE id = $1`, auditID)
	if err == nil {
		t.Fatal("expected trigger error on DELETE audit_logs")
	}

	// 2. Commission rules partial unique index invariant (isolated in rolled-back tx)
	func() {
		tx, beginErr := conn.Begin(ctx)
		if beginErr != nil {
			t.Fatalf("begin tx: %v", beginErr)
		}
		defer func() { _ = tx.Rollback(ctx) }()

		_, orgID := seedOrganizerFixture(t, ctx, conn, fmt.Sprintf("p8-inv-%d", time.Now().UnixNano()))
		evID := seedEventFixture(t, ctx, conn, orgID, "Invariant Concert", 50)

		_, _ = tx.Exec(ctx, `SAVEPOINT sp_comm`)
		if _, execErr := tx.Exec(ctx, `
			INSERT INTO commission_rules (scope_type, event_id, rate, is_active)
			VALUES ('EVENT', $1, 5.00, TRUE)
		`, evID); execErr != nil {
			t.Fatalf("insert first active event rule: %v", execErr)
		}
		_, dupErr := tx.Exec(ctx, `
			INSERT INTO commission_rules (scope_type, event_id, rate, is_active)
			VALUES ('EVENT', $1, 7.50, TRUE)
		`, evID)
		assertPgErrorCode(t, dupErr, "23505")
		_, _ = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT sp_comm`)
	}()

	// 3. Orphan storage sweeper against real organizer_documents/event_documents/event_images rows
	// Seed committed fixtures after tx rollback so GORM pool sees evID cleanly.
	gormDB, err := database.Connect(ctx, dsn, database.PoolConfig{
		MaxOpenConns:           4,
		MaxIdleConns:           2,
		ConnMaxLifetimeMinutes: 5,
		ConnMaxIdleTimeMinutes: 2,
	})
	if err != nil {
		t.Fatalf("gorm connect: %v", err)
	}
	sqlDB, _ := gormDB.DB()
	defer func() { _ = sqlDB.Close() }()

	sweeperOrgUserID, orgID := seedOrganizerFixture(t, ctx, conn, fmt.Sprintf("p8-sweeper-%d", time.Now().UnixNano()))
	evID := seedEventFixture(t, ctx, conn, orgID, "Sweeper Concert", 50)

	tempUploadDir := t.TempDir()
	store, err := storage.NewLocalStorageService(tempUploadDir)
	if err != nil {
		t.Fatalf("NewLocalStorageService: %v", err)
	}

	activeKey := "events/active-permit.pdf"
	orphanKey := "events/orphan-crash.pdf"
	for _, k := range []string{activeKey, orphanKey} {
		if _, saveErr := store.Save(ctx, k, bytes.NewReader([]byte("%PDF-1.7\nok"))); saveErr != nil {
			t.Fatalf("Save(%s): %v", k, saveErr)
		}
		old := time.Now().UTC().Add(-26 * time.Hour)
		_ = os.Chtimes(filepath.Join(tempUploadDir, filepath.FromSlash(k)), old, old)
	}

	if err := gormDB.Exec(`
		INSERT INTO event_documents (event_id, document_type, file_name, storage_key, mime_type, file_size)
		VALUES (?, 'PERMIT', 'active.pdf', ?, 'application/pdf', 12)
	`, evID, activeKey).Error; err != nil {
		t.Fatalf("seed event_document: %v", err)
	}
	t.Cleanup(func() {
		_ = gormDB.Exec(`DELETE FROM event_documents WHERE storage_key = ?`, activeKey).Error
		_ = gormDB.Exec(`DELETE FROM events WHERE id = ?`, evID).Error
		_ = gormDB.Exec(`DELETE FROM organizer_profiles WHERE id = ?`, orgID).Error
		_ = gormDB.Exec(`DELETE FROM users WHERE id = ? AND id NOT IN (SELECT user_id FROM audit_logs WHERE user_id IS NOT NULL)`, sweeperOrgUserID).Error
	})

	sweeper, err := jobs.NewStorageOrphanSweeper(
		store,
		repositories.NewStorageKeyLookupRepository(gormDB),
		time.Minute,
		24*time.Hour,
		100,
	)
	if err != nil {
		t.Fatalf("NewStorageOrphanSweeper: %v", err)
	}
	deleted, err := sweeper.SweepOnce(ctx)
	if err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("expected 1 orphan deleted, got %d", deleted)
	}
	if _, statErr := os.Stat(filepath.Join(tempUploadDir, filepath.FromSlash(activeKey))); statErr != nil {
		t.Fatalf("expected activeKey preserved on disk: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(tempUploadDir, filepath.FromSlash(orphanKey))); !os.IsNotExist(statErr) {
		t.Fatalf("expected orphanKey deleted from disk, statErr=%v", statErr)
	}
}

func TestQRSecretRotationCompatibility(t *testing.T) {
	t.Parallel()

	signerV1, err := utils.NewQRSigner("v1:secret-alpha-0123456789abcdef")
	if err != nil {
		t.Fatalf("NewQRSigner v1: %v", err)
	}
	payloadV1, _, err := signerV1.SignTicketQR("TKT-ROTATE-001")
	if err != nil {
		t.Fatalf("SignTicketQR v1: %v", err)
	}

	// Rotate to v2 primary while retaining v1 for verifying previously issued tickets
	signerRotated, err := utils.NewQRSigner("v2:secret-beta-0123456789abcdef,v1:secret-alpha-0123456789abcdef")
	if err != nil {
		t.Fatalf("NewQRSigner rotated: %v", err)
	}
	ticketNum, ok := signerRotated.VerifyTicketQR(payloadV1)
	if !ok || ticketNum != "TKT-ROTATE-001" {
		t.Fatalf("expected rotated signer to accept v1 ticket, got ok=%v ticketNum=%q", ok, ticketNum)
	}

	payloadV2, _, err := signerRotated.SignTicketQR("TKT-ROTATE-002")
	if err != nil {
		t.Fatalf("SignTicketQR v2: %v", err)
	}
	ticketNum2, ok2 := signerRotated.VerifyTicketQR(payloadV2)
	if !ok2 || ticketNum2 != "TKT-ROTATE-002" {
		t.Fatalf("expected rotated signer to verify new v2 ticket")
	}
}
