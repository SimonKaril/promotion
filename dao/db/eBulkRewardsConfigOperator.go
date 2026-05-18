package db

import (
	"context"

	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type EBulkRewardsConfigOperator struct {
	mixin.SessionMixin
}

func (o *EBulkRewardsConfigOperator) Create(ctx context.Context, row *model.EBulkRewardsConfig) error {
	return o.GetSessionContext(ctx).Create(row).Error
}

func (o *EBulkRewardsConfigOperator) Update(ctx context.Context, row *model.EBulkRewardsConfig) error {
	return o.GetSessionContext(ctx).Save(row).Error
}

func (o *EBulkRewardsConfigOperator) Get(ctx context.Context, id uint64) (*model.EBulkRewardsConfig, error) {
	m := &model.EBulkRewardsConfig{Id: id}
	return m, o.GetSessionContext(ctx).Where(m).First(m).Error
}

func (o *EBulkRewardsConfigOperator) GetByPromotionId(ctx context.Context, promotionId int64) (*model.EBulkRewardsConfig, error) {
	m := &model.EBulkRewardsConfig{PromotionId: promotionId}
	return m, o.GetSessionContext(ctx).Where(m).First(m).Error
}

func (o *EBulkRewardsConfigOperator) GetWithDetails(ctx context.Context, id uint64, promotionId int64) (*model.EBulkRewardsConfig, error) {
	var m model.EBulkRewardsConfig
	q := o.GetSessionContext(ctx).
		Preload("Promotion").
		Preload("Numbers")
	switch {
	case id > 0:
		return &m, q.Where("id = ?", id).First(&m).Error
	case promotionId > 0:
		return &m, q.Where("promotion_id = ?", promotionId).First(&m).Error
	default:
		return nil, gorm.ErrRecordNotFound
	}
}

func (o *EBulkRewardsConfigOperator) List(ctx context.Context, scope ...Scopef) ([]model.EBulkRewardsConfig, int64, error) {
	var rows []model.EBulkRewardsConfig
	var total int64
	return rows, total, o.GetSessionContext(ctx).Scopes(scope...).Find(&rows).
		Offset(-1).Limit(-1).Count(&total).Error
}

func (o *EBulkRewardsConfigOperator) ListWithPromotionAndNumbers(ctx context.Context, scope ...Scopef) ([]model.EBulkRewardsConfig, int64, error) {
	var rows []model.EBulkRewardsConfig
	var total int64
	return rows, total, o.GetSessionContext(ctx).
		Preload("Promotion").
		Preload("Numbers").
		Scopes(scope...).Find(&rows).
		Offset(-1).Limit(-1).Count(&total).Error
}

func (o *EBulkRewardsConfigOperator) ListWithPromotion(ctx context.Context, scope ...Scopef) ([]model.EBulkRewardsConfig, error) {
	var rows []model.EBulkRewardsConfig
	return rows, o.GetSessionContext(ctx).
		Preload("Promotion").
		Scopes(scope...).Find(&rows).Error
}

func newEBulkRewardsConfigOpr(conn gorm.DB) *EBulkRewardsConfigOperator {
	opr := &EBulkRewardsConfigOperator{}
	opr.SetTable(model.TableNameEBulkRewardsConfig)
	opr.SetConnection(conn)
	return opr
}
