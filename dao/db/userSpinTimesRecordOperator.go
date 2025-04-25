package db

import (
	"context"
	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"gorm.io/gorm"
	"time"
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

func (u *UserSpinTimesRecordOperator) GetByModel(ctx context.Context, where *model.UserSpinTimesRecord, scopes ...Scopef) (*model.UserSpinTimesRecord, error) {
	var m model.UserSpinTimesRecord
	return &m, u.GetSessionContext(ctx).Where(where).Scopes(scopes...).Find(&m).Error
}

func (u *UserSpinTimesRecordOperator) Save(ctx context.Context, m ...*model.UserSpinTimesRecord) error {
	return u.GetSessionContext(ctx).Save(m).Error
}

func (u *UserSpinTimesRecordOperator) Create(ctx context.Context, m ...*model.UserSpinTimesRecord) error {
	return u.GetSessionContext(ctx).Create(m).Error
}

func (u *UserSpinTimesRecordOperator) GetNearestRecordByUserIds(ctx context.Context, userIds []int64, promotionId int64) ([]*model.UserSpinTimesRecord, error) {
	list := make([]*model.UserSpinTimesRecord, 0, len(userIds))

	subQuery := u.GetSessionContext(ctx).
		Select("user_id AS uid, MAX(id) AS latest_id").
		Where("user_id IN (?)", userIds).
		Where("promotion_id = ?", promotionId).
		Group("uid").
		Group("currency")

	return list, u.GetSessionContext(ctx).
		Joins("JOIN (?) AS latest ON user_spin_times_record.user_id = latest.uid AND user_spin_times_record.id = latest.latest_id", subQuery).
		Find(&list).Error
}

func (u *UserSpinTimesRecordOperator) PageListUserIds(ctx context.Context, promotionId int64, pageSize, offset int, loc *time.Location) ([]*model.UserSpinTimesRecord, error) {
	list := make([]*model.UserSpinTimesRecord, 0, pageSize)
	nowTimestamp := time.Now().In(loc).UnixMilli()
	yesterday := time.Now().In(loc).AddDate(0, 0, -1)
	lastDayTimestamp := time.Date(yesterday.Year(), yesterday.Month(), yesterday.Day(), 0, 0, 0, 0, loc).UnixMilli()

	query := u.GetSessionContext(ctx).
		Where("promotion_id = ?", promotionId).
		Where("residue_times > 0").
		Where("create_time <= ?", nowTimestamp).
		Where("create_time >= ?", lastDayTimestamp).
		Limit(pageSize).
		Offset(offset)

	return list, query.Find(&list).Error
}

func (u *UserSpinTimesRecordOperator) PageListByModel(ctx context.Context, where *model.UserSpinTimesRecord, scopes ...Scopef) (int64, []*model.UserSpinTimesRecord, error) {
	list := make([]*model.UserSpinTimesRecord, 0)
	var total int64
	return total, list, u.GetSessionContext(ctx).Where(where).Scopes(scopes...).Find(&list).Limit(-1).Offset(-1).Count(&total).Error
}

func (u *UserSpinTimesRecordOperator) CountByModel(ctx context.Context, where *model.UserSpinTimesRecord, scopes ...Scopef) (int64, error) {
	var count int64
	if where != nil {
		return count, u.GetSessionContext(ctx).Where(where).Scopes(scopes...).Count(&count).Error
	} else {
		return count, u.GetSessionContext(ctx).Scopes(scopes...).Count(&count).Error
	}
}

func (u *UserSpinTimesRecordOperator) SumUsedTimesByModel(ctx context.Context, where *model.UserSpinTimesRecord, scopes ...Scopef) (int64, error) {
	var total int64
	db := u.GetSessionContext(ctx).Scopes(scopes...).Select("COALESCE(sum(used_times), 0) as total")
	if where != nil {
		db = db.Where(where)
	}
	return total, db.Scan(&total).Error
}

func (u *UserSpinTimesRecordOperator) ListByUserIds(ctx context.Context, userIds []int64, promotionId int64, scopes ...Scopef) ([]*model.UserSpinTimesRecord, error) {
	list := make([]*model.UserSpinTimesRecord, 0)
	return list, u.GetSessionContext(ctx).Where("user_id IN (?)", userIds).Where("promotion_id = ?", promotionId).Scopes(scopes...).Find(&list).Error
}

func (u *UserSpinTimesRecordOperator) ClearUserLotteryTimes(ctx context.Context, promotionId int64) error {
	return u.GetSessionContext(ctx).Model(&model.UserSpinTimesRecord{}).Where("promotion_id = ?", promotionId).Update("residue_times", 0).Error
}
