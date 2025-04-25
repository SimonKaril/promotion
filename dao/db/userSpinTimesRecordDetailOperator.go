package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type UserSpinTimesRecordDetailOperator struct {
	mixin.SessionMixin
}

func newUserSpinTimesRecordDetailOpr(conn gorm.DB) *UserSpinTimesRecordDetailOperator {
	opr := &UserSpinTimesRecordDetailOperator{}
	opr.SetTable(model.TableNameUserSpinTimesRecordDetail)
	opr.SetConnection(conn)
	return opr
}

func (u *UserSpinTimesRecordDetailOperator) GetByModel(ctx context.Context, where *model.UserSpinTimesRecordDetail) (*model.UserSpinTimesRecordDetail, error) {
	var m model.UserSpinTimesRecordDetail
	return &m, u.GetSessionContext(ctx).Where(where).First(&m).Error
}

func (u *UserSpinTimesRecordDetailOperator) Exist(ctx context.Context, where *model.UserSpinTimesRecordDetail) (bool, error) {
	var exists bool
	return exists, u.GetSessionContext(ctx).Select("1").Where(where).Limit(1).Find(&exists).Error
}

func (u *UserSpinTimesRecordDetailOperator) Count(ctx context.Context, where *model.UserSpinTimesRecordDetail, scopes ...Scopef) (int64, error) {
	var count int64
	return count, u.GetSessionContext(ctx).Scopes(scopes...).Where(where).Count(&count).Error
}

func (u *UserSpinTimesRecordDetailOperator) Save(ctx context.Context, m ...*model.UserSpinTimesRecordDetail) error {
	return u.GetSessionContext(ctx).Save(m).Error
}

func (u *UserSpinTimesRecordDetailOperator) Create(ctx context.Context, m ...*model.UserSpinTimesRecordDetail) error {
	return u.GetSessionContext(ctx).Create(m).Error
}

func (u *UserSpinTimesRecordDetailOperator) PageListByModel(ctx context.Context, where *model.UserSpinTimesRecordDetail, scopes ...Scopef) (int64, []model.UserSpinTimesRecordDetail, error) {
	list := make([]model.UserSpinTimesRecordDetail, 0)
	var total int64
	return total, list, u.GetSessionContext(ctx).Where(where).Scopes(scopes...).Find(&list).Limit(-1).Offset(-1).Count(&total).Error
}

func (u *UserSpinTimesRecordDetailOperator) CountByModel(ctx context.Context, where *model.UserSpinTimesRecordDetail, scopes ...Scopef) (int64, error) {
	var count int64
	return count, u.GetSessionContext(ctx).Where(where).Scopes(scopes...).Count(&count).Error
}

func (u *UserSpinTimesRecordDetailOperator) GetLast(ctx context.Context, where *model.UserSpinTimesRecordDetail, scopes ...Scopef) (*model.UserSpinTimesRecordDetail, error) {
	var m model.UserSpinTimesRecordDetail
	return &m, u.GetSessionContext(ctx).Where(where).Scopes(scopes...).Last(&m).Error
}
