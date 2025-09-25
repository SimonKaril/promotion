package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type UserAmountFlowOperator struct {
	mixin.SessionMixin
}

func newUserAmountFlowOpr(conn gorm.DB) *UserAmountFlowOperator {
	opr := &UserAmountFlowOperator{}
	opr.SetTable(model.TableNameUserAmountFlow)
	opr.SetConnection(conn)
	return opr
}

func (opr *UserAmountFlowOperator) ListByUserIdsAndPromotion(ctx context.Context, userIds []int64, promotionId int64) ([]model.UserAmountFlow, error) {
	data := make([]model.UserAmountFlow, 0, len(userIds))
	return data, opr.GetSessionContext(ctx).Where("user_id IN (?)", userIds).Where("promotion_id = ?", promotionId).Find(&data).Error
}

func (opr *UserAmountFlowOperator) ListByUserId(ctx context.Context, userId, promotionId int64) ([]model.UserAmountFlow, error) {
	data := make([]model.UserAmountFlow, 0, 4)
	return data, opr.GetSessionContext(ctx).Where("user_id = ?", userId).Where("promotion_id = ?", promotionId).Find(&data).Error
}

func (opr *UserAmountFlowOperator) GetByModel(ctx context.Context, where *model.UserAmountFlow, scopes ...Scopef) (*model.UserAmountFlow, error) {
	var user model.UserAmountFlow
	if where != nil {
		return &user, opr.GetSessionContext(ctx).Where(where).Scopes(scopes...).First(&user).Error
	}
	return &user, opr.GetSessionContext(ctx).Scopes(scopes...).First(&user).Error
}

func (opr *UserAmountFlowOperator) Save(ctx context.Context, m *model.UserAmountFlow) error {
	return opr.GetSessionContext(ctx).Save(m).Error
}

func (opr *UserAmountFlowOperator) UpdateByModel(ctx context.Context, where *model.UserAmountFlow, addAmountFlow int64) error {
	return opr.GetSessionContext(ctx).Where(where).Update("promotion_amount_flow", gorm.Expr("promotion_amount_flow + ?", addAmountFlow)).Error
}

func (opr *UserAmountFlowOperator) Create(ctx context.Context, data []*model.UserAmountFlow) error {
	return opr.GetSessionContext(ctx).Create(data).Error
}

func (opr *UserAmountFlowOperator) ListByUserIds(ctx context.Context, userIds []int64, scopes ...Scopef) ([]model.UserAmountFlow, error) {
	data := make([]model.UserAmountFlow, 0, len(userIds))
	return data, opr.GetSessionContext(ctx).Where("user_id IN (?)", userIds).Scopes(scopes...).Find(&data).Error
}

func (opr *UserAmountFlowOperator) ListByPromotionIds(ctx context.Context, promotionIds []int64, scopes ...Scopef) ([]model.UserAmountFlow, error) {
	data := make([]model.UserAmountFlow, 0)
	return data, opr.GetSessionContext(ctx).Where("promotion_id IN (?)", promotionIds).Scopes(scopes...).Find(&data).Error
}
