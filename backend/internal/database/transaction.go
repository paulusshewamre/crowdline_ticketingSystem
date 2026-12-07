package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"gorm.io/gorm"
)

type transactionContextKey struct{}

type TransactionManager struct {
	db *gorm.DB
}

func NewTransactionManager(db *gorm.DB) *TransactionManager {
	return &TransactionManager{db: db}
}

func (tm *TransactionManager) WithinTransaction(
	ctx context.Context,
	fn func(context.Context) error,
) error {
	if fn == nil {
		return fmt.Errorf("transaction callback cannot be nil")
	}

	if ctx == nil {
		return fmt.Errorf("transaction context cannot be nil")
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	// Reuse an ambient transaction from ctx so nested calls participate in
	// the outer unit of work instead of opening an independent connection.
	if existingTx, ok := ctx.Value(transactionContextKey{}).(*gorm.DB); ok && existingTx != nil {
		return fn(ctx)
	}

	if tm == nil || tm.db == nil {
		return fmt.Errorf("transaction manager database cannot be nil")
	}

	// Phase 1 v4.0 (§9.2, §13.3): explicitly enforce READ COMMITTED so
	// parent-row FOR UPDATE locking and triggers observe committed state.
	tx := tm.db.WithContext(ctx).Begin(&sql.TxOptions{
		Isolation: sql.LevelReadCommitted,
	})
	if tx.Error != nil {
		return fmt.Errorf("begin transaction: %w", tx.Error)
	}

	defer func() {
		if recovered := recover(); recovered != nil {
			_ = tx.Rollback().Error
			panic(recovered)
		}
	}()

	txCtx := context.WithValue(
		ctx,
		transactionContextKey{},
		tx,
	)

	if err := fn(txCtx); err != nil {
		if rollbackErr := tx.Rollback().Error; rollbackErr != nil {
			return errors.Join(
				err,
				fmt.Errorf("rollback transaction: %w", rollbackErr),
			)
		}

		return err
	}

	if err := tx.Commit().Error; err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

func DBFromContext(
	ctx context.Context,
	defaultDB *gorm.DB,
) *gorm.DB {
	if ctx == nil {
		return defaultDB
	}

	tx, ok := ctx.Value(transactionContextKey{}).(*gorm.DB)
	if ok && tx != nil {
		if tx.Config != nil && tx.Statement != nil {
			return tx.WithContext(ctx)
		}

		return tx
	}

	if defaultDB == nil {
		return nil
	}

	return defaultDB.WithContext(ctx)
}
