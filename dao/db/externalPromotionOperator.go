package db

import (
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type ExternalPromotionOperator struct {
	mixin.SessionMixin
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
