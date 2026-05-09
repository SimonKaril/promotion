package db

import (
	"context"
	"time"

	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type EBulkRewardsConfigNumbersOperator struct {
	mixin.SessionMixin
}

func (o *EBulkRewardsConfigNumbersOperator) Create(ctx context.Context, row *model.EBulkRewardsConfigNumbers) error {
	if row.CreatedAt == 0 {
		row.CreatedAt = time.Now().Unix()
	}
	return o.GetSessionContext(ctx).Create(row).Error
}

func (o *EBulkRewardsConfigNumbersOperator) BatchCreate(ctx context.Context, rows []*model.EBulkRewardsConfigNumbers) error {
	if len(rows) == 0 {
		return nil
	}
	now := time.Now().Unix()
	for _, r := range rows {
		if r.CreatedAt == 0 {
			r.CreatedAt = now
		}
	}
	return o.GetSessionContext(ctx).Create(rows).Error
}

func (o *EBulkRewardsConfigNumbersOperator) Update(ctx context.Context, row *model.EBulkRewardsConfigNumbers) error {
	return o.GetSessionContext(ctx).Save(row).Error
}

func (o *EBulkRewardsConfigNumbersOperator) Get(ctx context.Context, id uint64) (*model.EBulkRewardsConfigNumbers, error) {
	m := &model.EBulkRewardsConfigNumbers{Id: id}
	return m, o.GetSessionContext(ctx).Where(m).First(m).Error
}

func (o *EBulkRewardsConfigNumbersOperator) GetByPromotionAndUser(ctx context.Context, promotionId, userId int64) (*model.EBulkRewardsConfigNumbers, error) {
	m := &model.EBulkRewardsConfigNumbers{PromotionId: promotionId, UserId: userId}
	return m, o.GetSessionContext(ctx).Where(m).First(m).Error
}

func (o *EBulkRewardsConfigNumbersOperator) ListByPromotionId(ctx context.Context, promotionId []int64, scopes ...Scopef) ([]model.EBulkRewardsConfigNumbers, error) {
	var rows []model.EBulkRewardsConfigNumbers
	q := o.GetSessionContext(ctx).Where("promotion_id in (?)", promotionId).Scopes(scopes...)
	return rows, q.Find(&rows).Error
}

func (o *EBulkRewardsConfigNumbersOperator) List(ctx context.Context, scope ...Scopef) ([]model.EBulkRewardsConfigNumbers, int64, error) {
	var rows []model.EBulkRewardsConfigNumbers
	var total int64
	return rows, total, o.GetSessionContext(ctx).Scopes(scope...).Find(&rows).
		Offset(-1).Limit(-1).Count(&total).Error
}

func (o *EBulkRewardsConfigNumbersOperator) DeleteByPromotionId(ctx context.Context, promotionId int64) error {
	return o.GetSessionContext(ctx).Where("promotion_id = ?", promotionId).Delete(&model.EBulkRewardsConfigNumbers{}).Error
}

func newEBulkRewardsConfigNumbersOpr(conn gorm.DB) *EBulkRewardsConfigNumbersOperator {
	opr := &EBulkRewardsConfigNumbersOperator{}
	opr.SetTable(model.TableNameEBulkRewardsConfigNumbers)
	opr.SetConnection(conn)
	return opr
}
