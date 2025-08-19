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

func (l *LuckyWheelPromotionOperator) GetByPromotionId(ctx context.Context, promotionId int64, scope ...Scopef) (*model.LuckyWheelPromotion, error) {
	promotion := &model.LuckyWheelPromotion{PromotionId: promotionId}
	return promotion, l.GetSessionContext(ctx).Scopes(luckyWheelPromotionScope()).Where(promotion).Scopes(scope...).Find(promotion).Error
}

func (l *LuckyWheelPromotionOperator) ListByPromotionIds(ctx context.Context, promotionIds []int64, scope ...Scopef) ([]model.LuckyWheelPromotion, error) {
	promotions := make([]model.LuckyWheelPromotion, 0)
	return promotions, l.GetSessionContext(ctx).Scopes(luckyWheelPromotionScope()).Scopes(scope...).Where("promotion_id IN (?)", promotionIds).Find(&promotions).Error
}

func (l *LuckyWheelPromotionOperator) Get(ctx context.Context, id int64) (*model.LuckyWheelPromotion, error) {
	promotion := &model.LuckyWheelPromotion{Id: id}
	return promotion, l.GetSessionContext(ctx).Scopes(luckyWheelPromotionScope()).First(promotion).Error
}

type BulkUpdateLuckyWheelArgs struct {
	Promotion                 *model.LuckyWheelPromotion
	DeleteConditions          []model.LuckyWheelCondition
	DeletePrizes              []model.LuckyWheelPrize
	DeleteConditionCurrencies []model.LuckyWheelConditionCurrency
	DeleteGameTypes           []model.GameType
}

func (l *LuckyWheelPromotionOperator) BulkUpdates(ctx context.Context, args *BulkUpdateLuckyWheelArgs) error {
	return l.GetSessionContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Session(&gorm.Session{FullSaveAssociations: true}).Save(args.Promotion).Error; err != nil {
			return err
		}

		if len(args.DeleteConditions) > 0 {
			if err := tx.Table(model.TableNamePromotionCondition).Delete(args.DeleteConditions).Error; err != nil {
				return err
			}
		}

		if len(args.DeletePrizes) > 0 {
			if err := tx.Table(model.TableNameLuckyWheelPrize).Delete(args.DeletePrizes).Error; err != nil {
				return err
			}
		}

		if len(args.DeleteConditionCurrencies) > 0 {
			if err := tx.Table(model.TableNamePromotionConditionCurrency).Delete(args.DeleteConditionCurrencies).Error; err != nil {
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

func newLuckyWheelPromotionOpr(conn gorm.DB) *LuckyWheelPromotionOperator {
	opr := &LuckyWheelPromotionOperator{}
	opr.SetTable(model.TableNamePromotionRefer)
	opr.SetConnection(conn)
	return opr
}
