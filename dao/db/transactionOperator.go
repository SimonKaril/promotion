package db

import (
	"context"

	"git.168tzi.com/cash/common/database/mixin"
	"gorm.io/gorm"
)

type transactionOperator struct {
	mixin.SessionMixin
}

func (t *transactionOperator) TransactionWithSessionForwardV2(ctx context.Context, fs []func(ctx context.Context) error) error {
	return t.GetSessionContext(ctx).Transaction(func(tx *gorm.DB) error {
		txCtx := mixin.WithTx(ctx, tx)
		for _, f := range fs {
			if err := f(txCtx); err != nil {
				return err
			}
		}
		return nil
	})
}

func (t *transactionOperator) Execute(ctx context.Context, sql string) error {
	return t.GetSessionContext(ctx).Exec(sql).Error
}

func newTransactionOperator(conn gorm.DB) *transactionOperator {
	opr := transactionOperator{}
	opr.SetConnection(conn)
	return &opr
}
