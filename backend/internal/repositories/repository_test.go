package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"crowdline/backend/internal/database"
	"crowdline/backend/internal/domain"
	"crowdline/backend/internal/models"
)

func validateSafeTestDSN(rawDSN string) (string, error) {
	if strings.TrimSpace(rawDSN) == "" {
		return "", errors.New("TEST_DATABASE_URL is empty")
	}

	parsedURL, err := url.Parse(rawDSN)
	if err != nil {
		return "", fmt.Errorf("parse TEST_DATABASE_URL: %w", err)
	}

	if parsedURL.Scheme != "postgres" && parsedURL.Scheme != "postgresql" {
		return "", fmt.Errorf("TEST_DATABASE_URL scheme must be postgres or postgresql, got %q", parsedURL.Scheme)
	}

	if parsedURL.Hostname() != "127.0.0.1" {
		return "", fmt.Errorf("TEST_DATABASE_URL host must be 127.0.0.1, got %q", parsedURL.Hostname())
	}

	if parsedURL.Port() != "15432" {
		return "", fmt.Errorf("TEST_DATABASE_URL port must be 15432, got %q", parsedURL.Port())
	}

	dbName := strings.TrimPrefix(parsedURL.Path, "/")
	if dbName != "crowdline_isolated_test" {
		return "", fmt.Errorf("TEST_DATABASE_URL database must be crowdline_isolated_test, got %q", dbName)
	}

	return parsedURL.String(), nil
}

func setupRepoTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL repository integration test")
	}

	safeDSN, err := validateSafeTestDSN(databaseURL)
	if err != nil {
		t.Fatalf("unsafe TEST_DATABASE_URL rejected: %v", err)
	}

	db, err := database.Connect(
		context.Background(),
		safeDSN,
		database.PoolConfig{
			MaxOpenConns:           5,
			MaxIdleConns:           2,
			ConnMaxLifetimeMinutes: 30,
			ConnMaxIdleTimeMinutes: 5,
		},
	)
	if err != nil {
		t.Fatalf("connect to test database: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get SQL database: %v", err)
	}
	t.Cleanup(func() {
		_ = sqlDB.Close()
	})

	// Clean mutable tables before each test without failing on users
	// intentionally pinned by append-only audit_logs from earlier tests.
	cleanupSQL := []string{
		"DELETE FROM tickets",
		"DELETE FROM commission_records",
		"DELETE FROM commission_rules",
		"DELETE FROM payments",
		"DELETE FROM order_items",
		"DELETE FROM orders",
		"DELETE FROM reservation_items",
		"DELETE FROM reservations",
		"DELETE FROM ticket_categories",
		"DELETE FROM event_images",
		"DELETE FROM event_documents",
		"DELETE FROM events",
		"DELETE FROM organizer_documents",
		"DELETE FROM organizer_profiles",
		"DELETE FROM notifications",
		"DELETE FROM refresh_tokens",
		"DELETE FROM users WHERE id NOT IN (SELECT user_id FROM audit_logs WHERE user_id IS NOT NULL)",
	}
	for _, stmt := range cleanupSQL {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("clean (%s): %v", stmt, err)
		}
	}

	return db
}

func TestUserRepositoryIntegration(t *testing.T) {
	db := setupRepoTestDB(t)
	repo := NewUserRepository(db)
	ctx := context.Background()

	phone := "+251911223344"
	user := &models.User{
		FullName:     "Abebe Bikila",
		Email:        "  Abebe.Bikila@Example.COM ",
		PasswordHash: "$2a$12$abcdefghijklmnopqrstuvwxABCDEFGHIJKLMNOPQRSTUVWX12",
		Phone:        &phone,
		Role:         models.RoleCustomer,
		IsActive:     true,
		TokenVersion: 1,
	}

	if err := repo.Create(ctx, user); err != nil {
		t.Fatalf("create user: %v", err)
	}
	if user.ID == uuid.Nil {
		t.Fatal("expected generated UUID on created user")
	}
	if user.Email != "abebe.bikila@example.com" {
		t.Fatalf("expected canonical lowercase email, got %q", user.Email)
	}

	// Duplicate email with different casing must map to domain.ErrConflict
	dup := &models.User{
		FullName:     "Clone User",
		Email:        "ABEBE.BIKILA@example.com",
		PasswordHash: "$2a$12$abcdefghijklmnopqrstuvwxABCDEFGHIJKLMNOPQRSTUVWX12",
		Role:         models.RoleOrganizer,
		IsActive:     true,
		TokenVersion: 1,
	}
	err := repo.Create(ctx, dup)
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected domain.ErrConflict on duplicate email, got %v", err)
	}

	// Case-insensitive lookup
	fetched, err := repo.GetByEmail(ctx, "ABEBE.BIKILA@EXAMPLE.COM")
	if err != nil {
		t.Fatalf("get user by email: %v", err)
	}
	if fetched.ID != user.ID {
		t.Fatalf("expected user ID %s, got %s", user.ID, fetched.ID)
	}

	// UpdateProfile clears nullable phone to NULL
	updated, err := repo.UpdateProfile(ctx, user.ID, "Abebe B. Updated", nil)
	if err != nil {
		t.Fatalf("update profile: %v", err)
	}
	if updated.FullName != "Abebe B. Updated" || updated.Phone != nil {
		t.Fatalf("unexpected updated profile: %+v", updated)
	}

	// Password update bumps token_version 1 -> 2
	afterPwd, err := repo.UpdatePasswordAndBumpTokenVersion(ctx, user.ID, "$2a$12$newhashnewhashnewhashnewhashnewhashnewhashnewhash12")
	if err != nil {
		t.Fatalf("update password: %v", err)
	}
	if afterPwd.TokenVersion != 2 {
		t.Fatalf("expected token_version=2 after password change, got %d", afterPwd.TokenVersion)
	}

	// Deactivation bumps token_version 2 -> 3 and sets is_active=false
	deactivated, err := repo.UpdateStatus(ctx, user.ID, false, true)
	if err != nil {
		t.Fatalf("deactivate user: %v", err)
	}
	if deactivated.IsActive || deactivated.TokenVersion != 3 {
		t.Fatalf("expected is_active=false and token_version=3, got active=%v tv=%d", deactivated.IsActive, deactivated.TokenVersion)
	}

	// Reactivation restores is_active=true without bumping token_version
	reactivated, err := repo.UpdateStatus(ctx, user.ID, true, false)
	if err != nil {
		t.Fatalf("reactivate user: %v", err)
	}
	if !reactivated.IsActive || reactivated.TokenVersion != 3 {
		t.Fatalf("expected is_active=true and token_version=3, got active=%v tv=%d", reactivated.IsActive, reactivated.TokenVersion)
	}
}

func TestUserRepositoryListEscapingAndPaginationIntegration(t *testing.T) {
	db := setupRepoTestDB(t)
	repo := NewUserRepository(db)
	ctx := context.Background()

	t.Run("RoleActiveAndLikeEscaping", func(t *testing.T) {
		seed := []models.User{
			{
				FullName:     "Promo 100% Real",
				Email:        "promo-percent@crowdline.et",
				PasswordHash: "$2a$12$abcdefghijklmnopqrstuvwxABCDEFGHIJKLMNOPQRSTUVWX12",
				Role:         models.RoleOrganizer,
				IsActive:     false,
				TokenVersion: 1,
			},
			{
				FullName:     "Promo 1000 Real",
				Email:        "promo-decoy@crowdline.et",
				PasswordHash: "$2a$12$abcdefghijklmnopqrstuvwxABCDEFGHIJKLMNOPQRSTUVWX12",
				Role:         models.RoleOrganizer,
				IsActive:     false,
				TokenVersion: 1,
			},
			{
				FullName:     "Alpha_Beta Organizer",
				Email:        "alpha_beta@crowdline.et",
				PasswordHash: "$2a$12$abcdefghijklmnopqrstuvwxABCDEFGHIJKLMNOPQRSTUVWX12",
				Role:         models.RoleOrganizer,
				IsActive:     true,
				TokenVersion: 1,
			},
			{
				FullName:     "AlphaXBeta Organizer",
				Email:        "alphaxbeta@crowdline.et",
				PasswordHash: "$2a$12$abcdefghijklmnopqrstuvwxABCDEFGHIJKLMNOPQRSTUVWX12",
				Role:         models.RoleOrganizer,
				IsActive:     true,
				TokenVersion: 1,
			},
			{
				FullName:     `Ops\Team Lead`,
				Email:        "ops-backslash@crowdline.et",
				PasswordHash: "$2a$12$abcdefghijklmnopqrstuvwxABCDEFGHIJKLMNOPQRSTUVWX12",
				Role:         models.RoleCustomer,
				IsActive:     true,
				TokenVersion: 1,
			},
			{
				FullName:     "OpsTeam Lead",
				Email:        "opsteam@crowdline.et",
				PasswordHash: "$2a$12$abcdefghijklmnopqrstuvwxABCDEFGHIJKLMNOPQRSTUVWX12",
				Role:         models.RoleCustomer,
				IsActive:     true,
				TokenVersion: 1,
			},
		}

		for i := range seed {
			if err := repo.Create(ctx, &seed[i]); err != nil {
				t.Fatalf("create seed user %d: %v", i, err)
			}
		}

		orgRole := models.RoleOrganizer
		inactive := false
		list, total, err := repo.List(ctx, UserListFilter{
			Role:     &orgRole,
			IsActive: &inactive,
			Query:    "100%",
			Page:     1,
			Limit:    10,
		})
		if err != nil {
			t.Fatalf("list percent query: %v", err)
		}
		if total != 1 || len(list) != 1 || list[0].ID != seed[0].ID {
			t.Fatalf("expected only %s for literal %% query, got total=%d len=%d", seed[0].ID, total, len(list))
		}

		list, total, err = repo.List(ctx, UserListFilter{
			Query: "alpha_beta",
			Page:  1,
			Limit: 10,
		})
		if err != nil {
			t.Fatalf("list underscore query: %v", err)
		}
		if total != 1 || len(list) != 1 || list[0].ID != seed[2].ID {
			t.Fatalf("expected only %s for literal _ query, got total=%d len=%d", seed[2].ID, total, len(list))
		}

		list, total, err = repo.List(ctx, UserListFilter{
			Query: `ops\team`,
			Page:  1,
			Limit: 10,
		})
		if err != nil {
			t.Fatalf("list backslash query: %v", err)
		}
		if total != 1 || len(list) != 1 || list[0].ID != seed[4].ID {
			t.Fatalf("expected only %s for literal \\ query, got total=%d len=%d", seed[4].ID, total, len(list))
		}
	})

	t.Run("MaxPaginationLimit100", func(t *testing.T) {
		if err := db.Exec("DELETE FROM users WHERE id NOT IN (SELECT user_id FROM audit_logs WHERE user_id IS NOT NULL)").Error; err != nil {
			t.Fatalf("clean users before pagination subtest: %v", err)
		}

		const totalSeeded = 105
		runTag := fmt.Sprintf("pag-%d", time.Now().UnixNano())
		batch := make([]models.User, 0, totalSeeded)
		for i := 0; i < totalSeeded; i++ {
			batch = append(batch, models.User{
				FullName:     fmt.Sprintf("Paginated User %03d", i),
				Email:        fmt.Sprintf("%s-%03d@crowdline.et", runTag, i),
				PasswordHash: "$2a$12$abcdefghijklmnopqrstuvwxABCDEFGHIJKLMNOPQRSTUVWX12",
				Role:         models.RoleCustomer,
				IsActive:     true,
				TokenVersion: 1,
			})
		}
		if err := db.CreateInBatches(&batch, 50).Error; err != nil {
			t.Fatalf("batch insert users: %v", err)
		}

		// Default limit (20) when Limit <= 0
		defaultPage, total, err := repo.List(ctx, UserListFilter{Query: runTag, Page: 0, Limit: 0})
		if err != nil {
			t.Fatalf("list default pagination: %v", err)
		}
		if total != totalSeeded || len(defaultPage) != 20 {
			t.Fatalf("expected total=%d len=20 for default pagination, got total=%d len=%d", totalSeeded, total, len(defaultPage))
		}

		// Phase 1 v4.0 max limit cap of 100
		page1, total, err := repo.List(ctx, UserListFilter{Query: runTag, Page: 1, Limit: 200})
		if err != nil {
			t.Fatalf("list page 1 with limit 200: %v", err)
		}
		if total != totalSeeded || len(page1) != 100 {
			t.Fatalf("expected total=%d len=100 when Limit=200, got total=%d len=%d", totalSeeded, total, len(page1))
		}

		// Page 2 offset must also use the capped limit of 100, returning the remaining 5 users
		page2, total, err := repo.List(ctx, UserListFilter{Query: runTag, Page: 2, Limit: 200})
		if err != nil {
			t.Fatalf("list page 2 with limit 200: %v", err)
		}
		if total != totalSeeded || len(page2) != 5 {
			t.Fatalf("expected total=%d len=5 on page 2 when Limit=200, got total=%d len=%d", totalSeeded, total, len(page2))
		}
	})
}

func TestRefreshTokenRepositoryIntegration(t *testing.T) {
	db := setupRepoTestDB(t)
	txManager := database.NewTransactionManager(db)
	userRepo := NewUserRepository(db)
	tokenRepo := NewRefreshTokenRepository(db)
	ctx := context.Background()

	user1 := &models.User{
		FullName:     "Token Tester One",
		Email:        "tokens1@crowdline.et",
		PasswordHash: "$2a$12$abcdefghijklmnopqrstuvwxABCDEFGHIJKLMNOPQRSTUVWX12",
		Role:         models.RoleCustomer,
		IsActive:     true,
		TokenVersion: 1,
	}
	user2 := &models.User{
		FullName:     "Token Tester Two",
		Email:        "tokens2@crowdline.et",
		PasswordHash: "$2a$12$abcdefghijklmnopqrstuvwxABCDEFGHIJKLMNOPQRSTUVWX12",
		Role:         models.RoleCustomer,
		IsActive:     true,
		TokenVersion: 1,
	}
	for _, u := range []*models.User{user1, user2} {
		if err := userRepo.Create(ctx, u); err != nil {
			t.Fatalf("create user %s: %v", u.Email, err)
		}
	}

	familyA := uuid.New()
	familyB := uuid.New()
	familyC := uuid.New()
	familyUser2 := uuid.New()
	now := time.Now().UTC().Truncate(time.Microsecond)
	earlier := now.Add(-1 * time.Hour)
	logoutReason := models.RevokeReasonLogout

	tokA1 := &models.RefreshToken{
		UserID:    user1.ID,
		FamilyID:  familyA,
		TokenHash: "hash-a1",
		ExpiresAt: now.Add(7 * 24 * time.Hour),
	}
	tokA2 := &models.RefreshToken{
		UserID:    user1.ID,
		FamilyID:  familyA,
		TokenHash: "hash-a2",
		ExpiresAt: now.Add(7 * 24 * time.Hour),
	}
	tokB1 := &models.RefreshToken{
		UserID:    user1.ID,
		FamilyID:  familyB,
		TokenHash: "hash-b1",
		ExpiresAt: now.Add(7 * 24 * time.Hour),
	}
	tokCActive := &models.RefreshToken{
		UserID:    user1.ID,
		FamilyID:  familyC,
		TokenHash: "hash-c1",
		ExpiresAt: now.Add(7 * 24 * time.Hour),
	}
	tokCRevoked := &models.RefreshToken{
		UserID:       user1.ID,
		FamilyID:     familyC,
		TokenHash:    "hash-c-revoked",
		ExpiresAt:    now.Add(7 * 24 * time.Hour),
		RevokedAt:    &earlier,
		RevokeReason: &logoutReason,
	}
	tokOtherUser := &models.RefreshToken{
		UserID:    user2.ID,
		FamilyID:  familyUser2,
		TokenHash: "hash-u2",
		ExpiresAt: now.Add(7 * 24 * time.Hour),
	}

	for _, tok := range []*models.RefreshToken{tokA1, tokA2, tokB1, tokCActive, tokCRevoked, tokOtherUser} {
		if err := tokenRepo.Create(ctx, tok); err != nil {
			t.Fatalf("create token %s: %v", tok.TokenHash, err)
		}
	}

	// Lock and mark tokA1 rotated inside a transaction
	err := txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, err := tokenRepo.GetByHashForUpdate(txCtx, "hash-a1")
		if err != nil {
			return err
		}
		if locked.ID != tokA1.ID {
			t.Fatalf("expected locked token %s, got %s", tokA1.ID, locked.ID)
		}
		return tokenRepo.MarkRotated(txCtx, locked.ID, now)
	})
	if err != nil {
		t.Fatalf("rotate transaction failed: %v", err)
	}

	// Revoke familyA -> tokA2 becomes revoked, tokB1 stays active
	if err := tokenRepo.RevokeFamily(ctx, familyA, models.RevokeReasonReuseDetected, now); err != nil {
		t.Fatalf("revoke familyA: %v", err)
	}

	var checkA2, checkB1 models.RefreshToken
	if err := db.Where("id = ?", tokA2.ID).First(&checkA2).Error; err != nil {
		t.Fatalf("load tokA2: %v", err)
	}
	if checkA2.RevokedAt == nil || checkA2.RevokeReason == nil || *checkA2.RevokeReason != models.RevokeReasonReuseDetected {
		t.Fatalf("expected tokA2 revoked with REUSE_DETECTED, got %+v", checkA2)
	}

	if err := db.Where("id = ?", tokB1.ID).First(&checkB1).Error; err != nil {
		t.Fatalf("load tokB1: %v", err)
	}
	if checkB1.RevokedAt != nil {
		t.Fatalf("expected tokB1 in separate family to remain active, got %+v", checkB1)
	}

	// RevokeAllByUserID revokes all remaining active tokens for user1 without altering already-revoked tokens or user2's tokens
	revokeAllAt := now.Add(time.Minute)
	if err := tokenRepo.RevokeAllByUserID(ctx, user1.ID, models.RevokeReasonUserDeactivated, revokeAllAt); err != nil {
		t.Fatalf("revoke all user1 tokens: %v", err)
	}

	for _, id := range []uuid.UUID{tokB1.ID, tokCActive.ID} {
		var tok models.RefreshToken
		if err := db.Where("id = ?", id).First(&tok).Error; err != nil {
			t.Fatalf("load active user1 token %s: %v", id, err)
		}
		if tok.RevokedAt == nil || !tok.RevokedAt.Equal(revokeAllAt) {
			t.Fatalf("expected token %s revoked at %v, got %+v", id, revokeAllAt, tok.RevokedAt)
		}
		if tok.RevokeReason == nil || *tok.RevokeReason != models.RevokeReasonUserDeactivated {
			t.Fatalf("expected revoke_reason=%s on token %s, got %+v", models.RevokeReasonUserDeactivated, id, tok.RevokeReason)
		}
	}

	var checkCRevoked models.RefreshToken
	if err := db.Where("id = ?", tokCRevoked.ID).First(&checkCRevoked).Error; err != nil {
		t.Fatalf("load tokCRevoked: %v", err)
	}
	if checkCRevoked.RevokedAt == nil || !checkCRevoked.RevokedAt.Equal(earlier) ||
		checkCRevoked.RevokeReason == nil || *checkCRevoked.RevokeReason != models.RevokeReasonLogout {
		t.Fatalf("expected already-revoked token to preserve original metadata, got %+v", checkCRevoked)
	}

	var checkOtherUser models.RefreshToken
	if err := db.Where("id = ?", tokOtherUser.ID).First(&checkOtherUser).Error; err != nil {
		t.Fatalf("load tokOtherUser: %v", err)
	}
	if checkOtherUser.RevokedAt != nil || checkOtherUser.RevokeReason != nil {
		t.Fatalf("expected user2 token to remain active, got %+v", checkOtherUser)
	}
}

func TestRefreshTokenConcurrencyForUpdateIntegration(t *testing.T) {
	db := setupRepoTestDB(t)
	txManager := database.NewTransactionManager(db)
	userRepo := NewUserRepository(db)
	tokenRepo := NewRefreshTokenRepository(db)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	user := &models.User{
		FullName:     "Concurrency Tester",
		Email:        "concurrency@crowdline.et",
		PasswordHash: "$2a$12$abcdefghijklmnopqrstuvwxABCDEFGHIJKLMNOPQRSTUVWX12",
		Role:         models.RoleCustomer,
		IsActive:     true,
		TokenVersion: 1,
	}
	if err := userRepo.Create(ctx, user); err != nil {
		t.Fatalf("create user: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Microsecond)
	tok := &models.RefreshToken{
		UserID:    user.ID,
		FamilyID:  uuid.New(),
		TokenHash: "concurrent-lock-hash",
		ExpiresAt: now.Add(7 * 24 * time.Hour),
	}
	if err := tokenRepo.Create(ctx, tok); err != nil {
		t.Fatalf("create token: %v", err)
	}

	type tx2Result struct {
		observed *models.RefreshToken
		markErr  error
		txErr    error
	}

	tx1Locked := make(chan struct{})
	releaseTx1 := make(chan struct{})
	tx1Done := make(chan error, 1)

	tx2Attempting := make(chan struct{})
	tx2Acquired := make(chan struct{})
	tx2Done := make(chan tx2Result, 1)

	// Transaction 1 acquires the FOR UPDATE row lock and holds it until releaseTx1 is closed.
	go func() {
		err := txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
			locked, err := tokenRepo.GetByHashForUpdate(txCtx, tok.TokenHash)
			if err != nil {
				return err
			}
			close(tx1Locked)
			<-releaseTx1
			return tokenRepo.MarkRotated(txCtx, locked.ID, now)
		})
		tx1Done <- err
	}()

	select {
	case <-tx1Locked:
	case err := <-tx1Done:
		t.Fatalf("tx1 exited before locking row: %v", err)
	case <-ctx.Done():
		t.Fatalf("timed out waiting for tx1 to lock row: %v", ctx.Err())
	}

	// Transaction 2 competes for the exact same refresh_tokens row via GetByHashForUpdate.
	go func() {
		var res tx2Result
		res.txErr = txManager.WithinTransaction(ctx, func(txCtx context.Context) error {
			close(tx2Attempting)
			locked, err := tokenRepo.GetByHashForUpdate(txCtx, tok.TokenHash)
			if err != nil {
				return err
			}
			close(tx2Acquired)
			res.observed = locked
			res.markErr = tokenRepo.MarkRotated(txCtx, locked.ID, now.Add(time.Second))
			return nil
		})
		tx2Done <- res
	}()

	select {
	case <-tx2Attempting:
	case <-ctx.Done():
		t.Fatalf("timed out waiting for tx2 to start: %v", ctx.Err())
	}

	// Verify deterministically via PostgreSQL pg_stat_activity that tx2 is blocked waiting on the row lock.
	waitCtx, waitCancel := context.WithTimeout(ctx, 5*time.Second)
	defer waitCancel()
	for {
		select {
		case <-tx2Acquired:
			close(releaseTx1)
			t.Fatal("tx2 acquired FOR UPDATE row lock before tx1 committed")
		default:
		}

		var lockWaiters int64
		if err := db.WithContext(waitCtx).Raw(`
			SELECT COUNT(*)
			FROM pg_stat_activity
			WHERE pid <> pg_backend_pid()
			  AND datname = current_database()
			  AND state = 'active'
			  AND wait_event_type = 'Lock'
			  AND query ILIKE '%refresh_tokens%'
		`).Scan(&lockWaiters).Error; err != nil {
			close(releaseTx1)
			t.Fatalf("query pg_stat_activity for lock waiter: %v", err)
		}
		if lockWaiters > 0 {
			break
		}

		select {
		case <-waitCtx.Done():
			close(releaseTx1)
			t.Fatalf("timed out waiting for PostgreSQL to report tx2 waiting on row lock: %v", waitCtx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}

	// Confirm tx2 is still blocked right before releasing tx1.
	select {
	case <-tx2Acquired:
		close(releaseTx1)
		t.Fatal("tx2 unblocked before tx1 committed")
	default:
	}

	// Release tx1 so it marks the token rotated and commits.
	close(releaseTx1)

	select {
	case err := <-tx1Done:
		if err != nil {
			t.Fatalf("tx1 failed: %v", err)
		}
	case <-ctx.Done():
		t.Fatalf("timed out waiting for tx1 completion: %v", ctx.Err())
	}

	var res tx2Result
	select {
	case res = <-tx2Done:
	case <-ctx.Done():
		t.Fatalf("timed out waiting for tx2 completion: %v", ctx.Err())
	}

	if res.txErr != nil {
		t.Fatalf("tx2 failed: %v", res.txErr)
	}
	if res.observed == nil {
		t.Fatal("expected tx2 to observe locked refresh token after tx1 committed")
	}
	if res.observed.UsedAt == nil || !res.observed.UsedAt.Equal(now) {
		t.Fatalf("expected tx2 to observe committed UsedAt=%v, got %v", now, res.observed.UsedAt)
	}
	if res.observed.RevokedAt == nil || !res.observed.RevokedAt.Equal(now) {
		t.Fatalf("expected tx2 to observe committed RevokedAt=%v, got %v", now, res.observed.RevokedAt)
	}
	if res.observed.RevokeReason == nil || *res.observed.RevokeReason != models.RevokeReasonRotated {
		t.Fatalf("expected tx2 to observe RevokeReason=%s, got %v", models.RevokeReasonRotated, res.observed.RevokeReason)
	}
	if !errors.Is(res.markErr, domain.ErrConflict) {
		t.Fatalf("expected tx2 MarkRotated after tx1 commit to return domain.ErrConflict, got %v", res.markErr)
	}
}

func TestAuditLogRepositoryIntegration(t *testing.T) {
	db := setupRepoTestDB(t)
	auditRepo := NewAuditLogRepository(db)
	ctx := context.Background()

	t.Run("AppendOnlyBlocksUpdateAndDeleteWithoutUserFK", func(t *testing.T) {
		entityID := uuid.New()
		ip := "127.0.0.1"
		details, err := json.Marshal(map[string]string{"event": "token_reuse_check"})
		if err != nil {
			t.Fatalf("marshal details: %v", err)
		}

		// UserID is intentionally nil so append-only rows never pin test users via FK ON DELETE SET NULL.
		entry := &models.AuditLog{
			UserID:     nil,
			Action:     "REFRESH_TOKEN_REUSE_DETECTED",
			EntityType: "refresh_token",
			EntityID:   &entityID,
			Details:    details,
			IPAddress:  &ip,
		}
		if err := auditRepo.Create(ctx, entry); err != nil {
			t.Fatalf("create audit log: %v", err)
		}
		if entry.ID == uuid.Nil {
			t.Fatal("expected generated UUID on audit log")
		}

		updErr := db.Exec("UPDATE audit_logs SET action = 'TAMPERED' WHERE id = ?", entry.ID).Error
		if updErr == nil {
			t.Fatal("expected PostgreSQL trigger to block UPDATE on append-only audit_logs")
		}
		var updPgErr *pgconn.PgError
		if !errors.As(updErr, &updPgErr) || !strings.Contains(updPgErr.Message, "audit_logs is append-only") {
			t.Fatalf("expected append-only trigger error on UPDATE, got %v", updErr)
		}

		delErr := db.Exec("DELETE FROM audit_logs WHERE id = ?", entry.ID).Error
		if delErr == nil {
			t.Fatal("expected PostgreSQL trigger to block DELETE on append-only audit_logs")
		}
		var delPgErr *pgconn.PgError
		if !errors.As(delErr, &delPgErr) || !strings.Contains(delPgErr.Message, "audit_logs is append-only") {
			t.Fatalf("expected append-only trigger error on DELETE, got %v", delErr)
		}

		var persisted models.AuditLog
		if err := db.Where("id = ?", entry.ID).First(&persisted).Error; err != nil {
			t.Fatalf("reload audit log after blocked mutations: %v", err)
		}
		if persisted.Action != "REFRESH_TOKEN_REUSE_DETECTED" {
			t.Fatalf("expected original action preserved, got %q", persisted.Action)
		}
	})

	t.Run("EmptyDetailsAndIPNormalizeToSQLNull", func(t *testing.T) {
		emptyIP := ""
		whitespaceIP := "   "

		cases := []struct {
			name      string
			details   []byte
			ipAddress *string
		}{
			{
				name:      "nil details and nil ip",
				details:   nil,
				ipAddress: nil,
			},
			{
				name:      "empty slice details and empty string ip",
				details:   []byte{},
				ipAddress: &emptyIP,
			},
			{
				name:      "empty slice details and whitespace ip",
				details:   []byte{},
				ipAddress: &whitespaceIP,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				entityID := uuid.New()
				entry := &models.AuditLog{
					UserID:     nil,
					Action:     "SYSTEM_CHECK",
					EntityType: "system",
					EntityID:   &entityID,
					Details:    tc.details,
					IPAddress:  tc.ipAddress,
				}
				if err := auditRepo.Create(ctx, entry); err != nil {
					t.Fatalf("create normalized audit log: %v", err)
				}

				var row struct {
					DetailsIsNull bool
					IPIsNull      bool
				}
				if err := db.Raw(`
					SELECT details IS NULL AS details_is_null,
					       ip_address IS NULL AS ip_is_null
					FROM audit_logs
					WHERE id = ?
				`, entry.ID).Scan(&row).Error; err != nil {
					t.Fatalf("inspect SQL NULL columns: %v", err)
				}
				if !row.DetailsIsNull {
					t.Fatal("expected empty Details to persist as SQL NULL")
				}
				if !row.IPIsNull {
					t.Fatal("expected empty IPAddress to persist as SQL NULL")
				}
			})
		}
	})
}
