package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
	"strings"
)

type SignInRewardOperator struct {
	mixin.SessionMixin
}

func (s *SignInRewardOperator) GetByModel(ctx context.Context, reward *model.UserSignInReward, scopes ...Scopef) (*model.UserSignInReward, error) {
	r := &model.UserSignInReward{}
	return r, s.GetSessionContext(ctx).Where(reward).Scopes(scopes...).Error
}

func (s *SignInRewardOperator) Get(ctx context.Context, id int64) (*model.UserSignInReward, error) {
	r := &model.UserSignInReward{ID: id}
	return r, s.GetSessionContext(ctx).First(r).Error
}

func (s *SignInRewardOperator) List(ctx context.Context, scope ...Scopef) ([]*model.UserSignInReward, error) {
	list := make([]*model.UserSignInReward, 0)
	return list, s.GetSessionContext(ctx).Scopes(scope...).Order("id desc").Find(&list).Error
}

func (s *SignInRewardOperator) Page(ctx context.Context, size, page int, bankType string, scope ...Scopef) ([]*model.UserSignInReward, int64, error) {
	list := make([]*model.UserSignInReward, 0)
	var total int64
	var query *gorm.DB
	if bankType != "" {
		bankTypes := strings.Split(bankType, ",")
		query = s.GetSessionContext(ctx).Scopes(scope...).
			Order("user_sign_in_reward.id desc").
			Offset((page-1)*size).
			Limit(size).
			Joins("JOIN member_bank_type ON member_bank_type.user_id = user_sign_in_reward.user_id").
			Where("member_bank_type.current_type IN (?)", bankTypes)
	} else {
		query = s.GetSessionContext(ctx).Scopes(scope...).
			Order("id desc").
			Offset((page - 1) * size).
			Limit(size)
	}
	return list, total, query.Find(&list).Limit(-1).Offset(-1).Count(&total).Error
}

func (s *SignInRewardOperator) Save(ctx context.Context, reward *model.UserSignInReward) error {
	return s.GetSessionContext(ctx).Save(reward).Error
}

func (s *SignInRewardOperator) BatchCreate(ctx context.Context, rewards []*model.UserSignInReward) error {
	return s.GetSessionContext(ctx).Create(rewards).Error
}

func (s *SignInRewardOperator) UpdateColumn(ctx context.Context, column string, value any, scope ...Scopef) error {
	return s.GetSessionContext(ctx).Scopes(scope...).Update(column, value).Error
}

func newSignInRewardOpr(conn gorm.DB) *SignInRewardOperator {
	opr := SignInRewardOperator{}
	opr.SetTable(model.TableNameUserSignInReward)
	opr.SetConnection(conn)
	return &opr
}
