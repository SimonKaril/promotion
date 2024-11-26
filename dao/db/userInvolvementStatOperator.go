package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type UserInvolvementStatOperator struct {
	mixin.SessionMixin
}

func userInvolvementStatScope() Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Preload("Promotion")
	}
}

func (u *UserInvolvementStatOperator) GetUserInvolvement(ctx context.Context, userId int64, scopes ...Scopef) (*model.UserInvolvementStat, error) {
	stat := model.UserInvolvementStat{}
	return &stat, u.GetSessionContext(ctx).Scopes(userInvolvementStatScope()).Scopes(scopes...).First(&stat, "user_id = ?", userId).Error
}

func (u *UserInvolvementStatOperator) Delete(ctx context.Context, userId, promotionId int64) (bool, error) {
	db := u.GetSessionContext(ctx).Delete(&model.UserInvolvementStat{}, "user_id = ? AND promotion_id = ?", userId, promotionId)
	return db.RowsAffected > 0, db.Error
}

func newUserInvolvementStatOpr(conn gorm.DB) *UserInvolvementStatOperator {
	opr := &UserInvolvementStatOperator{}
	opr.SetTable(model.TableNameUserInvolvementStat)
	opr.SetConnection(conn)
	return opr
}
