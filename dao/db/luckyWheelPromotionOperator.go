package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type LuckyWheelPromotionOperator struct {
	mixin.SessionMixin
}

func luckyWheelPromotionScope() Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Preload("Promotion").
			Preload("LuckyWheelConditionList").
			Preload("LuckyWheelConditionList.CurrencyAmountInfo").
			Preload("LuckyWheelPrizeList").
			Preload("Promotion.GameTypeList")
	}
}

func (l *LuckyWheelPromotionOperator) Create(ctx context.Context, promotion *model.LuckyWheelPromotion) (*model.LuckyWheelPromotion, error) {
	return promotion, l.GetSessionContext(ctx).Create(promotion).Error
}

func (l *LuckyWheelPromotionOperator) GetByPromotionId(ctx context.Context, promotionId int64) (*model.LuckyWheelPromotion, error) {
	promotion := &model.LuckyWheelPromotion{PromotionId: promotionId}
	return promotion, l.GetSessionContext(ctx).Scopes(luckyWheelPromotionScope()).Where(promotion).Find(promotion).Error
}

func newLuckyWheelPromotionOpr(conn gorm.DB) *LuckyWheelPromotionOperator {
	opr := &LuckyWheelPromotionOperator{}
	opr.SetTable(model.TableNamePromotionRefer)
	opr.SetConnection(conn)
	return opr
}
