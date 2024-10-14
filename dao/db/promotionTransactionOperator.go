package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type PromotionTransactionOperator struct {
	mixin.SessionMixin
}

func (d *PromotionTransactionOperator) Get(ctx context.Context, transactionId string) (*model.PromotionTransaction, error) {
	var m model.PromotionTransaction
	return &m, d.GetSessionContext(ctx).Where("transaction_id = ?", transactionId).First(&m).Error
}

func (d *PromotionTransactionOperator) Create(ctx context.Context, transaction *model.PromotionTransaction) error {
	return d.GetSessionContext(ctx).Save(transaction).Error
}

func (d *PromotionTransactionOperator) CreateInviteTransaction(ctx context.Context, transaction *model.PromotionTransaction, stat *model.UserInvitationStat) error {
	lockStat := &model.UserInvitationStat{Id: stat.Id}
	return d.GetSessionContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(lockStat).Error; err != nil {
			return nil
		}
		if err := tx.Create(&transaction).Error; err != nil {
			return err
		}

		if stat.Disbursed {
			lockStat.Disbursed = stat.Disbursed
		}
		if stat.InviteeDisbursed {
			lockStat.InviteeDisbursed = stat.InviteeDisbursed
		}
		if err := tx.Table(model.TableNameUserInvitationStat).Updates(lockStat).Error; err != nil {
			return err
		}
		return nil
	})
}

func (d *PromotionTransactionOperator) List(ctx context.Context, where model.PromotionTransaction, createStart, createEnd int64) ([]model.PromotionTransaction, error) {
	var promotionTransactions []model.PromotionTransaction
	return promotionTransactions, d.GetSessionContext(ctx).
		Where(&where).Where("create_time between ? and ?", createStart, createEnd).
		Find(&promotionTransactions).Error
}

func (d *PromotionTransactionOperator) Sum(ctx context.Context, where model.PromotionTransaction, createStart, createEnd int64) (decimal.Decimal, error) {
	var total decimal.Decimal

	return total, d.GetSessionContext(ctx).
		Select("ifnull(sum(amount),0) as total").
		Where(&where).Where("create_time between ? and ?", createStart, createEnd).
		Take(&total).Error
}

func newPromotionTransactionOpr(conn gorm.DB) *PromotionTransactionOperator {
	opr := PromotionTransactionOperator{}
	opr.SetTable(model.TableNamePromotionTransaction)
	opr.SetConnection(conn)
	return &opr
}
