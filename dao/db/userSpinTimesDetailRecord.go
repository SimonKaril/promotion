package db

import (
	"context"

	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type UserSpinTimesDetailRecordOperator struct {
	mixin.SessionMixin
}

func newUserSpinTimesDetailRecordOpr(conn gorm.DB) *UserSpinTimesDetailRecordOperator {
	opr := &UserSpinTimesDetailRecordOperator{}
	opr.SetTable(model.TableNameUserSpinTimesDetailRecord)
	opr.SetConnection(conn)
	return opr
}

func (u *UserSpinTimesDetailRecordOperator) GetByModel(ctx context.Context, where model.UserSpinTimesDetailRecord) (*model.UserSpinTimesDetailRecord, error) {
	var m model.UserSpinTimesDetailRecord
	return &m, u.GetSessionContext(ctx).Where(&where).First(&m).Error
}

func (u *UserSpinTimesDetailRecordOperator) Count(ctx context.Context, where model.UserSpinTimesDetailRecord, scopes ...Scopef) (int64, error) {
	var count int64
	return count, u.GetSessionContext(ctx).Scopes(scopes...).Where(&where).Count(&count).Error
}

func (u *UserSpinTimesDetailRecordOperator) List(ctx context.Context, where model.UserSpinTimesDetailRecord, scopes ...Scopef) ([]*model.UserSpinTimesDetailRecord, int64, error) {
	var m []*model.UserSpinTimesDetailRecord
	var total int64
	return m, total, u.GetSessionContext(ctx).Where(&where).Scopes(scopes...).Find(&m).Offset(-1).Limit(-1).Count(&total).Error
}

func (u *UserSpinTimesDetailRecordOperator) Save(ctx context.Context, m *model.UserSpinTimesDetailRecord) error {
	return u.GetSessionContext(ctx).Save(m).Error
}
