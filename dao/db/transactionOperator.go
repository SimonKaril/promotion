package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"gorm.io/gorm"
)

type transactionOperator struct {
	mixin.SessionMixin
}

func (t *transactionOperator) TransactionWithSessionForward(ctx context.Context, fs []func() error, operators ...mixin.SessionMixinInterface) error {
	return t.GetSessionContext(ctx).Transaction(func(tx *gorm.DB) error {
		defer func() {
			for _, op := range operators {
				op.SetSession(nil)
			}
		}()
		for _, operator := range operators {
			operator.SetSession(tx)
		}
		for _, f := range fs {
			err := f()
			if err != nil {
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
