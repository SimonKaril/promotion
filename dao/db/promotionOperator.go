package db

import (
	"context"
	"encoding/json"

	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type PromotionOperator struct {
	mixin.SessionMixin
}

func PromotionScope() Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Preload("GameTypeList")
	}
}

func (d *PromotionOperator) Get(ctx context.Context, id int64) (*model.Promotion, error) {
	promotion := model.Promotion{Id: id}
	return &promotion, d.GetSessionContext(ctx).Scopes(PromotionScope()).First(&promotion).Error
}

func (d *PromotionOperator) GetWithBankType(ctx context.Context, id int64, userBank []string, scopes ...Scopef) (*model.Promotion, error) {
	promotion := model.Promotion{Id: id}
	if userBank == nil || len(userBank) == 0 {
		return &promotion, d.GetSessionContext(ctx).Scopes(PromotionScope()).First(&promotion).Error
	}
	jsonBytes, _ := json.Marshal(userBank)
	return &promotion, d.GetSessionContext(ctx).Scopes(PromotionScope()).Scopes(scopes...).Where("JSON_OVERLAPS(bank_type_list, ?) OR JSON_TYPE(bank_type_list) = 'NULL'", utils.B2S(jsonBytes)).First(&promotion).Error
}

func (d *PromotionOperator) List(ctx context.Context, scope ...Scopef) ([]model.Promotion, int64, error) {
	var promotions []model.Promotion
	var total int64
	return promotions, total, d.GetSessionContext(ctx).
		Scopes(PromotionScope()).Scopes(scope...).Order("sort desc,id desc").Find(&promotions).
		Offset(-1).Limit(-1).Count(&total).Error
}

func (d *PromotionOperator) ListWithBankType(ctx context.Context, userBank []string, scope ...Scopef) ([]model.Promotion, int64, error) {
	var promotions []model.Promotion
	var total int64
	if userBank == nil || len(userBank) == 0 {
		return promotions, total, d.GetSessionContext(ctx).
			Scopes(PromotionScope()).Scopes(scope...).Order("event_end desc, update_time desc, sort desc").Find(&promotions).
			Offset(-1).Limit(-1).Count(&total).Error
	}

	jsonBytes, _ := json.Marshal(userBank)
	return promotions, total, d.GetSessionContext(ctx).
		Scopes(PromotionScope()).Where("JSON_OVERLAPS(bank_type_list, ?) OR JSON_TYPE(bank_type_list) = 'NULL'", utils.B2S(jsonBytes)).Scopes(scope...).Order("event_end desc, update_time desc, sort desc").Find(&promotions).
		Offset(-1).Limit(-1).Count(&total).Error
}

func (d *PromotionOperator) GroupByCompanyId(ctx context.Context, scope ...Scopef) ([]model.Promotion, error) {
	var promotions []model.Promotion
	return promotions, d.GetSessionContext(ctx).Select("company_id, MAX(id) as id").
		Scopes(PromotionScope()).Scopes(scope...).Group("company_id").Find(&promotions).Error
}

func (d *PromotionOperator) GetByModel(ctx context.Context, where *model.Promotion, scope ...Scopef) (*model.Promotion, error) {
	var promotion model.Promotion
	if where != nil {
		return &promotion, d.GetSessionContext(ctx).
			Scopes(PromotionScope()).Where(where).Scopes(scope...).Find(&promotion).Error
	}

	return &promotion, d.GetSessionContext(ctx).
		Scopes(PromotionScope()).Scopes(scope...).Find(&promotion).Error
}

func (d *PromotionOperator) Count(ctx context.Context, scope ...Scopef) (int64, error) {
	var count int64
	return count, d.GetSessionContext(ctx).Model(&model.Promotion{}).Scopes(scope...).Count(&count).Error
}

func (d *PromotionOperator) Save(ctx context.Context, prom *model.Promotion) error {
	return d.GetSessionContext(ctx).Save(prom).Error
}

func newPromotionOpr(conn gorm.DB) *PromotionOperator {
	opr := PromotionOperator{}
	opr.SetTable(model.TableNamePromotion)
	opr.SetConnection(conn)
	return &opr
}
