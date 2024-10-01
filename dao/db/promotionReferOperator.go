package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type PromotionReferOperator struct {
	mixin.SessionMixin
}

func (p *PromotionReferOperator) DeleteByPromotionId(ctx context.Context, promotionId int64) error {
	return p.GetSessionContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("promotion_id = ?", promotionId).Delete(&model.PromotionRefer{}).Error; err != nil {
			return err
		}
		if err := tx.Where("promotion_id = ?", promotionId).Delete(&model.GameType{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Promotion{Id: promotionId}).Error
	})
}

func newPromotionReferDao(conn gorm.DB) *PromotionReferOperator {
	opr := PromotionReferOperator{}
	opr.SetConnection(conn)
	return &opr
}
