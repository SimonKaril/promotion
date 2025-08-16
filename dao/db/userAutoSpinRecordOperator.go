package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type UserAutoSpinOperator struct {
	mixin.SessionMixin
}

func (u *UserAutoSpinOperator) GroupUserBonus(ctx context.Context, promotionId, userId int64) ([]*model.UserAutoSpinRecord, error) {
	data := make([]*model.UserAutoSpinRecord, 0)
	return data, u.GetSessionContext(ctx).Select("currency, COALESCE(sum(bonus), 0) as bonus").Where("user_id = ?", userId).Where("promotion_id > ?", promotionId).Group("currency").Find(data).Error
}

func (u *UserAutoSpinOperator) Create(ctx context.Context, data *model.UserAutoSpinRecord) error {
	return u.GetSessionContext(ctx).Create(data).Error
}

func newUserAutoSpinOpr(conn gorm.DB) *UserAutoSpinOperator {
	opr := &UserAutoSpinOperator{}
	opr.SetTable(model.TableNameUserAutoSpinRecord)
	opr.SetConnection(conn)
	return opr
}
