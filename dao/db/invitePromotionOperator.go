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

func (o *InvitePromotionOperator) GetNowPromotion(ctx context.Context) (*model.InvitePromotion, error) {
	promotion := &model.InvitePromotion{}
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

type BulkUpdateInviteArgs struct {
	Promotion                 *model.InvitePromotion
	DeleteCustomCurrencies    []model.InvitePromotionCustomCurrency
	DeleteConditions          []model.InvitePromotionCondition
	DeleteConditionCurrencies []model.InviteConditionCurrency
	DeleteGameTypes           []model.GameType
}

// BulkUpdates updates promotion, custom currencies, conditions and condition currencies in a transaction
// It updates and create promotion and its association.
// when associated objected contains id, it will update the object, otherwise it will create the object.
func (o *InvitePromotionOperator) BulkUpdates(ctx context.Context, args *BulkUpdateInviteArgs) error {
	return o.GetSessionContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Session(&gorm.Session{FullSaveAssociations: true}).Save(args.Promotion).Error; err != nil {
			return err
		}

		if len(args.DeleteCustomCurrencies) > 0 {
			if err := tx.Table(model.TableNameInvitePromotionCustomCurrency).Delete(args.DeleteCustomCurrencies).Error; err != nil {
				return err
			}
		}

		if len(args.DeleteConditions) > 0 {
			if err := tx.Table(model.TableNameInvitePromotionCondition).Delete(args.DeleteConditions).Error; err != nil {
				return err
			}
		}

		if len(args.DeleteConditionCurrencies) > 0 {
			if err := tx.Table(model.TableNameInvitePromotionConditionCurrency).Delete(args.DeleteConditionCurrencies).Error; err != nil {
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

func newInvitePromotionOpr(conn gorm.DB) *InvitePromotionOperator {
	opr := &InvitePromotionOperator{}
	opr.SetTable(model.TableNamePromotionRefer)
	opr.SetConnection(conn)
	return opr
}
