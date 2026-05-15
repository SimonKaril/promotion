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

func (u *UserJoinRecordOperator) Get(ctx context.Context, userId int64, scopes ...Scopef) (*model.UserJoinRecord, error) {
	var record model.UserJoinRecord
	return &record, u.GetSessionContext(ctx).Scopes(userJoinRecordScope()).Scopes(scopes...).First(&record, "user_id = ?", userId).Error
}

func (u *UserJoinRecordOperator) Records(ctx context.Context, userId int64, scopes ...Scopef) ([]model.UserJoinRecord, error) {
	stats := make([]model.UserJoinRecord, 0)
	return stats, u.GetSessionContext(ctx).Scopes(scopes...).Find(&stats, "user_id = ?", userId).Error
}

func (u *UserJoinRecordOperator) Count(ctx context.Context, userId int64, scopes ...Scopef) (int64, error) {
	var total int64
	return total, u.GetSessionContext(ctx).Where("user_id = ?", userId).Scopes(scopes...).Count(&total).Error
}

func (u *UserJoinRecordOperator) Delete(ctx context.Context, userId, promotionId int64) (bool, error) {
	db := u.GetSessionContext(ctx).Delete(&model.UserJoinRecord{}, "user_id = ? AND promotion_id = ?", userId, promotionId)
	return db.RowsAffected > 0, db.Error
}

func (u *UserJoinRecordOperator) Create(ctx context.Context, userId int64, promotionId int64) error {
	return u.GetSessionContext(ctx).Create(&model.UserJoinRecord{UserId: userId, PromotionId: promotionId}).Error
}

func (u *UserJoinRecordOperator) Save(ctx context.Context, record ...*model.UserJoinRecord) error {
	return u.GetSessionContext(ctx).Save(record).Error
}

// RevertCompleteTime 把指定 join record 的 complete_time 复位为 0，用于 saga 补偿
func (u *UserJoinRecordOperator) RevertCompleteTime(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	return u.GetSessionContext(ctx).
		Model(&model.UserJoinRecord{}).
		Where("id IN ?", ids).
		Update("complete_time", 0).Error
}

func (u *UserJoinRecordOperator) ListByUserIds(ctx context.Context, userIds []int64, scopes ...Scopef) ([]model.UserJoinRecord, error) {
	stats := make([]model.UserJoinRecord, 0)
	return stats, u.GetSessionContext(ctx).Where("user_id IN (?)", userIds).Find(&stats).Error
}

func newUserJoinRecordOperator(conn gorm.DB) *UserJoinRecordOperator {
	opr := &UserJoinRecordOperator{}
	opr.SetTable(model.TableNameUserJoinRecord)
	opr.SetConnection(conn)
	return opr
}
