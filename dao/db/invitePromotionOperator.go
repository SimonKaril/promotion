package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type InvitePromotionOperator struct {
	mixin.SessionMixin
}

func userInvitePromotionScope() Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Preload("Promotion").
			Preload("InvitationPromotionConditionList").
			Preload("InvitationPromotionConditionList.CurrencyAmountInfoList").
			Preload("InvitePromotionCustom").
			Preload("InvitePromotionCustom.CurrencyAmountInfoList").
			Preload("Promotion.GameTypeList")
	}
}

func (o *InvitePromotionOperator) Get(ctx context.Context, id int64) (*model.InvitePromotion, error) {
	promotion := &model.InvitePromotion{Id: id}
	return promotion, o.GetSessionContext(ctx).Scopes(userInvitePromotionScope()).First(promotion).Error
}

func (o *InvitePromotionOperator) GetByPromotionId(ctx context.Context, promotionId int64) (*model.InvitePromotion, error) {
	promotion := &model.InvitePromotion{PromotionId: promotionId}
	return promotion, o.GetSessionContext(ctx).Scopes(userInvitePromotionScope()).Where(promotion).First(promotion).Error
}

func (o *InvitePromotionOperator) Create(ctx context.Context, promotion *model.InvitePromotion) (*model.InvitePromotion, error) {
	return promotion, o.GetSessionContext(ctx).Create(promotion).Error
}

func (o *InvitePromotionOperator) List(ctx context.Context, scope ...Scopef) ([]model.InvitePromotion, int64, error) {
	var promotions []model.InvitePromotion
	var total int64
	return promotions, total, o.GetSessionContext(ctx).
		Scopes(userInvitePromotionScope()).Scopes(scope...).Find(&promotions).
		Offset(-1).Limit(-1).Count(&total).Error
}

func newInvitePromotionOpr(conn gorm.DB) *InvitePromotionOperator {
	opr := &InvitePromotionOperator{}
	opr.SetTable(model.TableNamePromotionRefer)
	opr.SetConnection(conn)
	return opr
}
