package db

import (
	"context"

	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type UserSpinTimesRecordOperator struct {
	mixin.SessionMixin
}

func newUserSpinTimesRecordOpr(conn gorm.DB) *UserSpinTimesRecordOperator {
	opr := &UserSpinTimesRecordOperator{}
	opr.SetTable(model.TableNameUserSpinTimesRecord)
	opr.SetConnection(conn)
	return opr
}

func (u *UserSpinTimesRecordOperator) GetByModel(ctx context.Context, where model.UserSpinTimesRecord, scopes ...Scopef) (*model.UserSpinTimesRecord, error) {
	var m model.UserSpinTimesRecord
	return &m, u.GetSessionContext(ctx).Where(&where).Scopes(scopes...).First(&m).Error
}

func (u *UserSpinTimesRecordOperator) List(ctx context.Context, where model.UserSpinTimesRecord, scopes ...Scopef) ([]*model.UserSpinTimesRecord, int64, error) {
	var m []*model.UserSpinTimesRecord
	var total int64
	return m, total, u.GetSessionContext(ctx).Where(&where).Scopes(scopes...).Find(&m).Offset(-1).Limit(-1).Count(&total).Error
}

func (u *UserSpinTimesRecordOperator) Save(ctx context.Context, m *model.UserSpinTimesRecord) error {
	return u.GetSessionContext(ctx).Save(m).Error
}

func (u *UserSpinTimesRecordOperator) ChangeUserLotteryTimes(ctx context.Context, m *model.UserSpinTimesRecord) error {
	return nil
}
