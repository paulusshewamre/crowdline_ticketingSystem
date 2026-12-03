package database

import (
	"context"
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

	tx := tm.db.WithContext(ctx).Begin()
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
	tx, ok := ctx.Value(transactionContextKey{}).(*gorm.DB)
	if ok && tx != nil {
		return tx
	}

	return defaultDB.WithContext(ctx)
}
