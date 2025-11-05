package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type SignInPromotionOperator struct {
	mixin.SessionMixin
}

func SignInPromotionScope() Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Preload("Promotion").
			Preload("SignInPromotionConditionList").
			Preload("SignInPromotionConditionList.CurrencyAmountInfoList")
	}
}

func (o *SignInPromotionOperator) Get(ctx context.Context, id int64) (*model.SignInPromotion, error) {
	promotion := &model.SignInPromotion{Id: id}
	return promotion, o.GetSessionContext(ctx).Scopes(SignInPromotionScope()).First(promotion).Error
}

func (o *SignInPromotionOperator) GetByPromotionId(ctx context.Context, promotionId int64) (*model.SignInPromotion, error) {
	promotion := &model.SignInPromotion{PromotionId: promotionId}
	return promotion, o.GetSessionContext(ctx).Scopes(SignInPromotionScope()).Where(promotion).First(promotion).Error
}

func (o *SignInPromotionOperator) Create(ctx context.Context, promotion *model.SignInPromotion) error {
	return o.GetSessionContext(ctx).Create(promotion).Error
}

func (o *SignInPromotionOperator) Update(ctx context.Context, promotion *model.SignInPromotion, disableConditionId []int64, disableCurrencyId []int64) error {
	return o.GetSessionContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Session(&gorm.Session{FullSaveAssociations: true}).Save(promotion).Error; err != nil {
			return err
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

func (o *SignInPromotionOperator) List(ctx context.Context, scope ...Scopef) ([]model.SignInPromotion, int64, error) {
	var promotions []model.SignInPromotion
	var total int64
	return promotions, total, o.GetSessionContext(ctx).
		Scopes(SignInPromotionScope()).Scopes(scope...).Find(&promotions).
		Offset(-1).Limit(-1).Count(&total).Error
}

func newSignInPromotionOpr(conn gorm.DB) *SignInPromotionOperator {
	opr := SignInPromotionOperator{}
	opr.SetTable(model.TableNamePromotionRefer)
	opr.SetConnection(conn)
	return &opr
}
