package db

import (
	"context"
	"git.168tzi.com/cash/promotion/promEnum"

	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type PromotionTransactionOperator struct {
	mixin.SessionMixin
}

func (d *PromotionTransactionOperator) Get(ctx context.Context, transactionId string) (*model.PromotionTransaction, error) {
	var m model.PromotionTransaction
	return &m, d.GetSessionContext(ctx).Where("transaction_id = ?", transactionId).First(&m).Error
}

func (d *PromotionTransactionOperator) GetByModel(ctx context.Context, where model.PromotionTransaction) (*model.PromotionTransaction, error) {
	var m model.PromotionTransaction
	return &m, d.GetSessionContext(ctx).Where(&where).First(&m).Error
}

func (d *PromotionTransactionOperator) GetByUniqueKey(ctx context.Context, uniqueKey string) (*model.PromotionTransaction, error) {
	var m model.PromotionTransaction
	return &m, d.GetSessionContext(ctx).Where("unique_key = ?", uniqueKey).Or("new_unique_key = ?", uniqueKey).First(&m).Error
}

func (d *PromotionTransactionOperator) ListByUniqueKeys(ctx context.Context, uniqueKeys []string) ([]*model.PromotionTransaction, error) {
	m := make([]*model.PromotionTransaction, 0)
	return m, d.GetSessionContext(ctx).Where("new_unique_key IN ?", uniqueKeys).Find(&m).Error
}

func (d *PromotionTransactionOperator) Create(ctx context.Context, transaction ...*model.PromotionTransaction) error {
	return d.GetSessionContext(ctx).Create(transaction).Error
}

func (d *PromotionTransactionOperator) CreateInviteTransaction(ctx context.Context, transaction *model.PromotionTransaction) error {
	return d.GetSessionContext(ctx).Create(&transaction).Error
}

func (d *PromotionTransactionOperator) List(ctx context.Context, where model.PromotionTransaction, createStart, createEnd int64) ([]model.PromotionTransaction, error) {
	var promotionTransactions []model.PromotionTransaction
	return promotionTransactions, d.GetSessionContext(ctx).
		Where(&where).Where("create_time between ? and ?", createStart, createEnd).
		Find(&promotionTransactions).Error
}

func (d *PromotionTransactionOperator) ListWithScope(ctx context.Context, scopes ...Scopef) ([]model.PromotionTransaction, error) {
	var promotionTransactions []model.PromotionTransaction
	return promotionTransactions, d.GetSessionContext(ctx).Scopes(scopes...).
		Find(&promotionTransactions).Error
}

func (d *PromotionTransactionOperator) CountWithScope(ctx context.Context, scopes ...Scopef) (int64, error) {
	var total int64
	err := d.GetSessionContext(ctx).Model(&model.PromotionTransaction{}).Scopes(scopes...).Count(&total).Error
	return total, err
}

func (d *PromotionTransactionOperator) ListByGroup(ctx context.Context, scopes ...Scopef) ([]model.PromotionTransactionExt, error) {
	var promotionTransactions []model.PromotionTransactionExt
	return promotionTransactions, d.GetSessionContext(ctx).Model(model.PromotionTransaction{}).Select("user_id, currency, SUM(amount) as total_amount").Scopes(scopes...).Group("user_id, currency").
		Find(&promotionTransactions).Error
}

func (d *PromotionTransactionOperator) Sum(ctx context.Context, where model.PromotionTransaction, createStart, createEnd int64) (decimal.Decimal, error) {
	var total decimal.Decimal

	return total, d.GetSessionContext(ctx).
		Select("ifnull(sum(amount),0) as total").
		Where(&where).Where("create_time between ? and ?", createStart, createEnd).
		Take(&total).Error
}

func (o *PromotionTransactionOperator) FindInviterTransactions(ctx context.Context, scope ...Scopef) ([]model.PromotionTransactionExt, error) {
	var transactions []model.PromotionTransactionExt
	return transactions, o.GetSessionContext(ctx).Scopes(scope...).Find(&transactions).Error
}

func (o *PromotionTransactionOperator) Counts(ctx context.Context, scope ...Scopef) ([]model.PromotionTransactionCountExt, error) {
	var counts []model.PromotionTransactionCountExt
	return counts, o.GetSessionContext(ctx).Model(&model.PromotionTransaction{}).
		Group("promotion_id").
		Select("promotion_id, count(1) as count").
		Scopes(scope...).
		Find(&counts).Error
}

func (o *PromotionTransactionOperator) GroupUserAutoSpinBonus(ctx context.Context, userId, promotionId int64) ([]*model.PromotionTransaction, error) {
	data := make([]*model.PromotionTransaction, 0)
	return data, o.GetSessionContext(ctx).Select("currency, COALESCE(sum(amount), 0) as amount, MAX(promotion_id) as promotion_id").Where("user_id = ? AND promotion_id > ? AND source = ?", userId, promotionId, promEnum.PromotionAwardSourceAutoSpin).Group("currency").Find(&data).Error
}

func newPromotionTransactionOpr(conn gorm.DB) *PromotionTransactionOperator {
	opr := PromotionTransactionOperator{}
	opr.SetTable(model.TableNamePromotionTransaction)
	opr.SetConnection(conn)
	return &opr
}
