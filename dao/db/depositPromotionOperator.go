package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type DepositPromotionOperator struct {
	mixin.SessionMixin
}

func depositPromotionScope() Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Preload("Promotion").
			Preload("DepositPromotionConditionList").
			Preload("DepositPromotionConditionList.CurrencyAmountInfoList").
			Preload("Promotion.GameTypeList")
	}
}

func (o *DepositPromotionOperator) Get(ctx context.Context, id int64) (*model.DepositPromotion, error) {
	promotion := &model.DepositPromotion{Id: id}
	return promotion, o.GetSessionContext(ctx).Scopes(depositPromotionScope()).First(promotion).Error
}

func (o *DepositPromotionOperator) GetByPromotionId(ctx context.Context, promotionId int64) (*model.DepositPromotion, error) {
	promotion := &model.DepositPromotion{PromotionId: promotionId}
	return promotion, o.GetSessionContext(ctx).Scopes(depositPromotionScope()).Where(promotion).First(promotion).Error
}

func (o *DepositPromotionOperator) Create(ctx context.Context, promotion *model.DepositPromotion) error {
	return o.GetSessionContext(ctx).Create(promotion).Error
}

func (o *DepositPromotionOperator) Update(ctx context.Context, promotion *model.DepositPromotion, disableGameTypeIds []int64, disableConditionId []int64, disableCurrencyId []int64) error {
	return o.GetSessionContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Session(&gorm.Session{FullSaveAssociations: true}).Save(promotion).Error; err != nil {
			return err
		}

		if len(disableGameTypeIds) > 0 {
			if err := tx.Table(model.TableNameGameType).Where("id IN (?)", disableGameTypeIds).Where("promotion_id = ?", promotion.PromotionId).Delete(nil).Error; err != nil {
				return err
			}
		}

		if len(disableConditionId) > 0 {
			if err := tx.Table(model.TableNamePromotionCondition).Where("id IN (?)", disableConditionId).Delete(nil).Error; err != nil {
				return err
			}
		}

		if len(disableCurrencyId) > 0 {
			if err := tx.Table(model.TableNamePromotionConditionCurrency).Where("id IN (?)", disableCurrencyId).Delete(nil).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

func (o *DepositPromotionOperator) List(ctx context.Context, scope ...Scopef) ([]model.DepositPromotion, int64, error) {
	var promotions []model.DepositPromotion
	var total int64
	return promotions, total, o.GetSessionContext(ctx).
		Scopes(depositPromotionScope()).Scopes(scope...).Find(&promotions).
		Offset(-1).Limit(-1).Count(&total).Error
}

func newDepositPromotionOpr(conn gorm.DB) *DepositPromotionOperator {
	opr := DepositPromotionOperator{}
	opr.SetTable(model.TableNamePromotionRefer)
	opr.SetConnection(conn)
	return &opr
}
