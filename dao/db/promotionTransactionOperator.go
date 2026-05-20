package db

import (
	"context"
	"time"

	"git.168tzi.com/cash/promotion/promEnum"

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

// GetByIdUnscoped 按主键 id 拉取 promotion_transaction（含已软删行）
// invite / luckyWheel 的 disbursement 状态机会在 grant 失败时把 row 标 status=2 + 软删，
// 重新进入 activity 时必须用 Unscoped 才能看到这条"已 compensate"的行做幂等判断，
// 否则普通查询会拿不到任何行 → 误以为可以重发 → 重复发奖
func (d *PromotionTransactionOperator) GetByIdUnscoped(ctx context.Context, id int64) (*model.PromotionTransaction, error) {
	var m model.PromotionTransaction
	return &m, d.GetSessionContext(ctx).Unscoped().Where("id = ?", id).First(&m).Error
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

// ListUndeletedByTransactionIds 按 transaction_id 批量拉取未软删的 promotion_transaction（status 0 或 1）
// 给 deposit/signIn 状态机的 catch_dup 流程用：INSERT 撞唯一索引时，在这里查回去看看是不是
// 上一次 attempt 已经成功（status=1，复用 NewUniqueKey 返回 success）或还卡在 pending（status=0，回 error）
//
// gorm soft_delete:milli 自动给查询追加 delete_time = 0，因此 status=2（失败已软删）行天然不会出现
func (d *PromotionTransactionOperator) ListUndeletedByTransactionIds(ctx context.Context, transactionIds []string) ([]*model.PromotionTransaction, error) {
	if len(transactionIds) == 0 {
		return nil, nil
	}
	m := make([]*model.PromotionTransaction, 0)
	return m, d.GetSessionContext(ctx).Where("transaction_id IN ?", transactionIds).Find(&m).Error
}

// UpdateStatusByIds 把指定 id 的 promotion_transaction.status 更新成给定值
// 状态机成功路径用，把 status 从 0(pending) 翻到 1(granted)
func (d *PromotionTransactionOperator) UpdateStatusByIds(ctx context.Context, ids []int64, status int8) error {
	if len(ids) == 0 {
		return nil
	}
	return d.GetSessionContext(ctx).
		Model(&model.PromotionTransaction{}).
		Where("id IN ?", ids).
		Update("status", status).Error
}

// SoftDeleteAndMarkFailed 状态机失败路径用：同时把 status 置为 2 并打上 delete_time
// 落到 DB 上等价于"软删 + 标记失败"，让 retry 时不会撞唯一键 (delete_time 已不为 0)，
// 同时审计上能区分"主动失败"与"未来其它原因软删"
func (d *PromotionTransactionOperator) SoftDeleteAndMarkFailed(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	return d.GetSessionContext(ctx).
		Model(&model.PromotionTransaction{}).
		Where("id IN ?", ids).
		Updates(map[string]any{
			"status":      promEnum.PromotionTransactionStatusFailed,
			"delete_time": time.Now().UnixMilli(),
		}).Error
}

func (d *PromotionTransactionOperator) Create(ctx context.Context, transaction ...*model.PromotionTransaction) error {
	return d.GetSessionContext(ctx).Create(transaction).Error
}

func (d *PromotionTransactionOperator) CreateInviteTransaction(ctx context.Context, transaction *model.PromotionTransaction) error {
	return d.GetSessionContext(ctx).Create(&transaction).Error
}

// BatchCreateInviteTransaction 单次 INSERT 写入多条邀请送 promotion_transaction，
// 使用 ON CONFLICT DO NOTHING 兼容 invite scheduler 的幂等语义：
// 已存在的 transaction_id 在重试轮次中被静默跳过，不会让整个批次失败；
// 调用方仍然按 (txn.TransactionId, param.InviterId) 给所有项发布 kafka，
// 重试场景下也能补偿 disbursement workflow（与 CreateInviteTransaction + IsDuplicateKeyError 旧路径行为一致）。
func (d *PromotionTransactionOperator) BatchCreateInviteTransaction(ctx context.Context, transactions []*model.PromotionTransaction) error {
	if len(transactions) == 0 {
		return nil
	}
	return d.GetSessionContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(transactions).Error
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
