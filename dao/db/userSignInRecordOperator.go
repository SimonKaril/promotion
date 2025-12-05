package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/promEnum"
	"gorm.io/gorm"
)

type SignInRecordOperator struct {
	mixin.SessionMixin
}

func (s *SignInRecordOperator) GetByModel(ctx context.Context, record *model.UserSignInRecord, scopes ...Scopef) (*model.UserSignInRecord, error) {
	r := &model.UserSignInRecord{}
	return r, s.GetSessionContext(ctx).Where(record).Scopes(scopes...).Last(r).Error
}

func (s *SignInRecordOperator) Save(ctx context.Context, record *model.UserSignInRecord) error {
	return s.GetSessionContext(ctx).Save(record).Error
}

func (s *SignInRecordOperator) BatchSave(ctx context.Context, records []*model.UserSignInRecord) error {
	return utils.BatchSave(s.GetSessionContext(ctx), records)
}

func (s *SignInRecordOperator) GetNotGenerateData(ctx context.Context, scopes ...Scopef) ([]*model.UserSignInRecord, error) {
	data := make([]*model.UserSignInRecord, 0)
	return data, s.GetSessionContext(ctx).Scopes(UnScoped()).Where("award_generated = ?", promEnum.SignInAwardNotProcess).Find(&data).Error
}

func (s *SignInRecordOperator) Del(ctx context.Context, record *model.UserSignInRecord) error {
	return s.GetSessionContext(ctx).Delete(record).Error
}

func newSignInRecordOpr(conn gorm.DB) *SignInRecordOperator {
	opr := SignInRecordOperator{}
	opr.SetTable(model.TableNameUserSignInRecord)
	opr.SetConnection(conn)
	return &opr
}
