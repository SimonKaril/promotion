package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type UserSpinsOperator struct {
	mixin.SessionMixin
}

func newUserSpinsOpr(conn gorm.DB) *UserSpinsOperator {
	opr := &UserSpinsOperator{}
	opr.SetTable(model.TableNameUserSpins)
	opr.SetConnection(conn)
	return opr
}

func (u *UserSpinsOperator) Count(ctx context.Context, scopes ...Scopef) (int64, error) {
	var spins int64
	if err := u.GetSessionContext(ctx).Scopes(scopes...).Count(&spins).Error; err != nil {
		return 0, err
	}
	return spins, nil
}

func (u *UserSpinsOperator) List(ctx context.Context, scopes ...Scopef) ([]model.UserSpins, error) {
	var userSpins []model.UserSpins
	return userSpins, u.GetSessionContext(ctx).Scopes(scopes...).Find(userSpins).Error
}
