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

func (p *PromotionReferOperator) DeleteByPromotionId(ctx context.Context, promotionId int64, isLuckyWheel bool) error {
	return p.GetSessionContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("promotion_id = ?", promotionId).Delete(&model.PromotionRefer{}).Error; err != nil {
			return err
		}
		if err := tx.Where("promotion_id = ?", promotionId).Delete(&model.GameType{}).Error; err != nil {
			return err
		}
		if isLuckyWheel {
			if err := tx.Table(model.TableNameUserSpinTimesRecord).Where("promotion_id = ?", promotionId).Delete(&model.UserSpinTimesRecord{}).Error; err != nil {
				return err
			}
			if err := tx.Table(model.TableNameUserSpinTimesRecordDetail).Where("promotion_id = ?", promotionId).Delete(&model.UserSpinTimesRecordDetail{}).Error; err != nil {
				return err
			}
		}

		return tx.Delete(&model.Promotion{Id: promotionId}).Error
	})
}

func (p *PromotionReferOperator) UpdateDeposit(ctx context.Context, promotion *model.DepositPromotion, disableGameTypeIds []int64, disableConditionId []int64, disableCurrencyId []int64) error {
	return p.GetSessionContext(ctx).Session(&gorm.Session{FullSaveAssociations: true}).Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(promotion).Error; err != nil {
			return err
		}

		if len(disableGameTypeIds) > 0 {
			if err := tx.Where("id IN (?)", disableGameTypeIds).Where("promotion_id = ?", promotion.PromotionId).Delete(&model.GameType{}).Error; err != nil {
				return err
			}
		}

		if len(disableConditionId) > 0 {
			if err := tx.Where("id IN (?)", disableConditionId).Delete(&model.DepositPromotionCondition{}).Error; err != nil {
				return err
			}
		}

		if len(disableCurrencyId) > 0 {
			if err := tx.Where("id IN (?)", disableCurrencyId).Delete(&model.DepositConditionCurrency{}).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

func (p *PromotionReferOperator) UpdateFirstDeposit(ctx context.Context, promotion *model.FirstDepositPromotion, disableGameTypeIds []int64, disableConditionId []int64, disableCurrencyId []int64) error {
	return p.GetSessionContext(ctx).Session(&gorm.Session{FullSaveAssociations: true}).Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(promotion).Error; err != nil {
			return err
		}

		if len(disableGameTypeIds) > 0 {
			if err := tx.Where("id IN (?)", disableGameTypeIds).Delete(&model.GameType{}).Error; err != nil {
				return err
			}
		}

		if len(disableConditionId) > 0 {
			if err := tx.Where("id IN (?)", disableConditionId).Delete(&model.DepositPromotionCondition{}).Error; err != nil {
				return err
			}
		}

		if len(disableCurrencyId) > 0 {
			if err := tx.Where("id IN (?)", disableCurrencyId).Delete(&model.DepositConditionCurrency{}).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

func newPromotionReferDao(conn gorm.DB) *PromotionReferOperator {
	opr := PromotionReferOperator{}
	opr.SetConnection(conn)
	return &opr
}
