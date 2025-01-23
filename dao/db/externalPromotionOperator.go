package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type ExternalPromotionOperator struct {
	mixin.SessionMixin
}

func (e *ExternalPromotionOperator) Save(ctx context.Context, promotion *model.ExternalPromotion) (*model.ExternalPromotion, error) {
	return promotion, e.GetSessionContext(ctx).Session(&gorm.Session{FullSaveAssociations: true}).Transaction(func(tx *gorm.DB) error {
		return tx.Save(promotion).Error
	})
}

func (e *ExternalPromotionOperator) GetByPromotionId(ctx context.Context, promotionId int64) (*model.ExternalPromotion, error) {
	promotion := &model.ExternalPromotion{PromotionId: promotionId}
	return promotion, e.GetSessionContext(ctx).Scopes(externalPromotionScope()).Where(promotion).First(promotion).Error
}

func (e *ExternalPromotionOperator) Get(ctx context.Context, id int64) (*model.ExternalPromotion, error) {
	promotion := &model.ExternalPromotion{Id: id}
	return promotion, e.GetSessionContext(ctx).Scopes(externalPromotionScope()).First(promotion).Error
}

func externalPromotionScope() Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Preload("Promotion")
	}
}

func newExternalPromotionOpr(conn gorm.DB) *ExternalPromotionOperator {
	opr := ExternalPromotionOperator{}
	opr.SetTable(model.TableNamePromotionRefer)
	opr.SetConnection(conn)
	return &opr
}
