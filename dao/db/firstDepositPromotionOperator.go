package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type FirstDepositPromotionOperator struct {
	mixin.SessionMixin
}

func firstFirstDepositPromotionScope() Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Preload("Promotion").
			Preload("FirstDepositPromotionConditionList").
			Preload("FirstDepositPromotionConditionList.CurrencyAmountInfoList").
			Preload("Promotion.GameTypeList")
	}
}

func (d *FirstDepositPromotionOperator) Get(ctx context.Context, id int64) (*model.FirstDepositPromotion, error) {
	promotion := &model.FirstDepositPromotion{Id: id}
	return promotion, d.GetSessionContext(ctx).Scopes(firstFirstDepositPromotionScope()).First(promotion).Error
}

func (d *FirstDepositPromotionOperator) GetByPromotionId(ctx context.Context, promotionId int64) (*model.FirstDepositPromotion, error) {
	promotion := &model.FirstDepositPromotion{PromotionId: promotionId}
	return promotion, d.GetSessionContext(ctx).Scopes(firstFirstDepositPromotionScope()).Where(promotion).First(promotion).Error
}

func (d *FirstDepositPromotionOperator) Create(ctx context.Context, promotion *model.FirstDepositPromotion) error {
	return d.GetSessionContext(ctx).Create(promotion).Error
}

func (o *FirstDepositPromotionOperator) Update(ctx context.Context, promotion *model.FirstDepositPromotion, disableGameTypeIds []int64, disableConditionId []int64, disableCurrencyId []int64) error {
	return o.GetSessionContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Session(&gorm.Session{FullSaveAssociations: true}).Save(promotion).Error; err != nil {
			return err
		}

		if err := tx.Table(model.TableNameGameType).Where("id IN (?)", disableGameTypeIds).Delete(nil).Error; err != nil {
			return err
		}

		if err := tx.Table(model.TableNamePromotionCondition).Where("id IN (?)", disableConditionId).Delete(nil).Error; err != nil {
			return err
		}

		if err := tx.Table(model.TableNamePromotionConditionCurrency).Where("id IN (?)", disableCurrencyId).Delete(nil).Error; err != nil {
			return err
		}

		return nil
	})
}

func (d *FirstDepositPromotionOperator) List(ctx context.Context, scope ...Scopef) ([]model.FirstDepositPromotion, int64, error) {
	var promotions []model.FirstDepositPromotion
	var total int64
	return promotions, total, d.GetSessionContext(ctx).
		Scopes(firstFirstDepositPromotionScope()).Scopes(scope...).Find(&promotions).
		Offset(-1).Limit(-1).Count(&total).Error
}

func newFirstDepositPromotionOpr(conn gorm.DB) *FirstDepositPromotionOperator {
	opr := FirstDepositPromotionOperator{}
	opr.SetTable(model.TableNamePromotionRefer)
	opr.SetConnection(conn)
	return &opr
}
