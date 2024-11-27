package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
)

type UserJoinRecordOperator struct {
	mixin.SessionMixin
}

func userJoinRecordScope() Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Preload("Promotion")
	}
}

func (u *UserJoinRecordOperator) List(ctx context.Context, userId int64, scopes ...Scopef) ([]model.UserJoinRecord, error) {
	stats := make([]model.UserJoinRecord, 0)
	return stats, u.GetSessionContext(ctx).Scopes(userJoinRecordScope()).Scopes(scopes...).Find(&stats, "user_id = ?", userId).Error
}

func (u *UserJoinRecordOperator) Records(ctx context.Context, userId int64, scopes ...Scopef) ([]model.UserJoinRecord, error) {
	stats := make([]model.UserJoinRecord, 0)
	return stats, u.GetSessionContext(ctx).Scopes(scopes...).Find(&stats, "user_id = ?", userId).Error
}

func (u *UserJoinRecordOperator) Delete(ctx context.Context, userId, promotionId int64) (bool, error) {
	db := u.GetSessionContext(ctx).Delete(&model.UserJoinRecord{}, "user_id = ? AND promotion_id = ?", userId, promotionId)
	return db.RowsAffected > 0, db.Error
}

func newUserInvolvementStatOpr(conn gorm.DB) *UserJoinRecordOperator {
	opr := &UserJoinRecordOperator{}
	opr.SetTable(model.TableNameUserJoinRecord)
	opr.SetConnection(conn)
	return opr
}
