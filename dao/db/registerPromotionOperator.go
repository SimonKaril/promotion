package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type RegisterPromotionOperator struct {
	mixin.SessionMixin
}

func firstRegisterPromotionScope() Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Preload("Promotion").
			Preload("RegisterPromotionConditionList").
			Preload("RegisterPromotionConditionList.CurrencyAmountInfoList").
			Preload("Promotion.GameTypeList")
	}
}

func (d *RegisterPromotionOperator) Get(ctx context.Context, id int64) (*model.RegisterPromotion, error) {
	promotion := &model.RegisterPromotion{Id: id}
	return promotion, d.GetSessionContext(ctx).Scopes(firstRegisterPromotionScope()).First(promotion).Error
}

func (d *RegisterPromotionOperator) GetByPromotionId(ctx context.Context, promotionId int64) (*model.RegisterPromotion, error) {
	promotion := &model.RegisterPromotion{PromotionId: promotionId}
	return promotion, d.GetSessionContext(ctx).Scopes(firstRegisterPromotionScope()).Where(promotion).First(promotion).Error
}

func (d *RegisterPromotionOperator) Create(ctx context.Context, promotion *model.RegisterPromotion) error {
	return d.GetSessionContext(ctx).Create(promotion).Error
}

func (d *RegisterPromotionOperator) List(ctx context.Context, scope ...Scopef) ([]model.RegisterPromotion, int64, error) {
	var promotions []model.RegisterPromotion
	var total int64
	return promotions, total, d.GetSessionContext(ctx).
		Scopes(firstRegisterPromotionScope()).Scopes(scope...).Find(&promotions).
		Offset(-1).Limit(-1).Count(&total).Error
}

type BulkUpdateRegisterArgs struct {
	Promotion            *model.RegisterPromotion
	DeleteConditions     []model.RegisterPromotionCondition
	DeleteCondCurrencies []model.RegisterConditionCurrency
	DeleteGameTypes      []model.GameType
}

func (d *RegisterPromotionOperator) BulkUpdates(ctx context.Context, args *BulkUpdateRegisterArgs) error {
	return d.GetSessionContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Session(&gorm.Session{FullSaveAssociations: true}).Updates(args.Promotion).Error; err != nil {
			return err
		}

		if len(args.DeleteConditions) > 0 {
			if err := tx.Table(model.TableNamePromotionCondition).Delete(args.DeleteConditions).Error; err != nil {
				return err
			}
		}

		if len(args.DeleteCondCurrencies) > 0 {
			if err := tx.Table(model.TableNamePromotionConditionCurrency).Delete(args.DeleteCondCurrencies).Error; err != nil {
				return err
			}
		}

		if len(args.DeleteGameTypes) > 0 {
			if err := tx.Table(model.TableNameGameType).Delete(args.DeleteGameTypes).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

func newRegisterPromotionOpr(conn gorm.DB) *RegisterPromotionOperator {
	opr := RegisterPromotionOperator{}
	opr.SetTable(model.TableNamePromotionRefer)
	opr.SetConnection(conn)
	return &opr
}
